package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/identity"
	"github.com/JorgeBoscan/techlatam/internal/platform/mailer"
)

const (
	paramName = "/techlatam/dev/database-url"
	paramARN  = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"
)

// Each part of the fetched address has its own marker.
const (
	markUser  = "MARKUSER"
	markPass  = "MARKPASS"
	markHost  = "zqhostmark.test"
	markDB    = "MARKDBNAME"
	markQuery = "MARKQUERYPASS"
	// closedHost is where the started API's database "lives": a real host with a closed port.
	closedHost = "127.0.0.1"
)

var allMarkers = []string{markUser, markPass, markHost, closedHost, markDB, markQuery}

type recordingDeleter struct{ usernames []string }

// syncBuffer is a log sink the server goroutine and the test can share.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// captureConsole sends stdout and stderr to a pipe until the returned function
// is called (or the test ends), and restores the default logger the API
// replaces. The function returns everything written to the console: a stray
// fmt.Println of the address would show up there, not in the log sink.
func captureConsole(t *testing.T) func() string {
	t.Helper()
	oldLogger, oldOut, oldErr := slog.Default(), os.Stdout, os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = w, w
	piped := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		piped <- string(b)
	}()
	var text string
	finished := false
	finish := func() string {
		if !finished {
			finished = true
			os.Stdout, os.Stderr = oldOut, oldErr
			slog.SetDefault(oldLogger)
			_ = w.Close()
			text = <-piped
			_ = r.Close()
		}
		return text
	}
	t.Cleanup(func() { finish() })
	return finish
}

// runBounded runs the API with its own deadline. A run that wrongly accepts
// its settings keeps serving until the deadline, so the test fails after
// seconds instead of hanging until the test binary times out.
func runBounded(t *testing.T, logOut io.Writer, readParameter parameterReader) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := run(ctx, logOut, readParameter)
	if ctx.Err() != nil {
		t.Fatal("run() was still serving after 2s: it accepted a setting or address it must refuse")
	}
	return err
}

// clearEnv clears every setting the program can read, so a developer's .env
// (which make test exports) cannot change the result.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range config.Keys() {
		t.Setenv(k, "")
	}
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "")
}

// setEnv clears every setting, then sets AUTH_MODE=dev and vars (which may override it).
func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	clearEnv(t)
	t.Setenv("AUTH_MODE", config.AuthModeDev)
	t.Setenv("ADMIN_TOTP_KEY", testAdminKey)
	t.Setenv("PROFILE_CV_COOLDOWN_DAYS", "30")
	t.Setenv("PROFILE_CORRECTION_WINDOW_HOURS", "24")
	t.Setenv("AI_MONTHLY_BUDGET_USD", "3")
	t.Setenv("COST_CEILING_USD", "10")
	t.Setenv("COST_ALERT_USD", "5")
	t.Setenv("SITE_URL", "https://site.example.test")
	t.Setenv("API_URL", "https://api.example.test")
	t.Setenv("MCP_URL", "https://mcp.example.test/mcp")
	for k, v := range vars {
		t.Setenv(k, v)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	tcp, ok := l.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("listener has no TCP address")
	}
	return tcp.Port
}

// closedAddress is a database address where nothing listens.
func closedAddress(t *testing.T, query string) string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s%s", markUser, markPass, closedHost, freePort(t), markDB, query)
}

// fakeParameter answers only for the one name or ARN the API must ask for.
func fakeParameter(want, value string, err error) parameterReader {
	return func(_ context.Context, name string) (string, error) {
		if name != want {
			return "", errors.New("unexpected parameter " + name)
		}
		return value, err
	}
}

// assertNoMarker fails if text holds any marker, or any 5-character piece of
// one: a log line with only the tail of the address is still a leak.
func assertNoMarker(t *testing.T, what, text string) {
	t.Helper()
	const piece = 5
	for _, m := range allMarkers {
		for i := 0; i+piece <= len(m); i++ {
			if strings.Contains(text, m[i:i+piece]) {
				t.Errorf("%s contains part of %q (%q): %s", what, m, m[i:i+piece], text)
				break
			}
		}
	}
}

// startAPI runs the API at debug level (so debug lines are checked too) and
// returns its port, a log sink, the console text so far and a stop function
// that returns run's error.
func startAPI(
	t *testing.T,
	paramSetting string,
	param parameterReader,
) (port int, logs *syncBuffer, console func() string, stop func() error) {
	t.Helper()
	return startAPIWith(t, map[string]string{"DATABASE_URL_PARAMETER": paramSetting}, param)
}

// startAPIWith is startAPI with its own settings added to LOG_LEVEL, API_PORT and AUTH_MODE=dev.
func startAPIWith(
	t *testing.T,
	vars map[string]string,
	param parameterReader,
) (port int, logs *syncBuffer, console func() string, stop func() error) {
	t.Helper()
	port = freePort(t)
	env := map[string]string{"LOG_LEVEL": "debug", "API_PORT": fmt.Sprint(port)}
	for k, v := range vars {
		env[k] = v
	}
	setEnv(t, env)
	console = captureConsole(t)
	logs = &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, logs, param) }()
	stop = func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("run did not return after its context ended")
			return nil
		}
	}
	t.Cleanup(func() { cancel() })
	return port, logs, console, stop
}

func waitForHealth(t *testing.T, port int) *http.Response {
	t.Helper()
	url := fmt.Sprintf("http://127.0.0.1:%d/healthz", port)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		//nolint:gosec,noctx // test request to a loopback URL built from a test-chosen port
		resp, err := http.Get(url)
		if err == nil {
			return resp
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("nothing answered %s within 5 seconds", url)
	return nil
}

// The API starts with only the AWS settings and a stand-in parameter store,
// listens on its port, and answers /healthz with the database stopped: the
// address points where nothing listens. The setting may be a parameter name
// or a parameter ARN; the store is asked for exactly what the setting holds.
func TestRun_StartsWithOnlyAWSSettingsAndAnswersHealthWithoutTheDatabase(t *testing.T) {
	for name, setting := range map[string]string{"parameter name": paramName, "parameter ARN": paramARN} {
		t.Run(name, func(t *testing.T) {
			address := closedAddress(t, "?password="+markQuery)
			port, logs, console, stop := startAPI(t, setting, fakeParameter(setting, address, nil))

			resp := waitForHealth(t, port)
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET /healthz = %d, want 200 with the database stopped", resp.StatusCode)
			}
			if err := stop(); err != nil {
				t.Fatalf("run() = %v after a clean stop", err)
			}
			assertNoMarker(t, "the startup log", logs.String())
			assertNoMarker(t, "stdout and stderr", console())
			if !strings.Contains(logs.String(), "listening") {
				t.Errorf("the startup log does not say the API is listening: %s", logs.String())
			}
		})
	}
}

// A database address (or other text) in DATABASE_URL_PARAMETER is refused at
// startup, and the refusal never repeats it.
func TestRun_RefusesADatabaseAddressAsTheParameterSetting(t *testing.T) {
	address := closedAddress(t, "?password="+markQuery)
	setEnv(t, map[string]string{
		"LOG_LEVEL": "debug", "API_PORT": fmt.Sprint(freePort(t)), "DATABASE_URL_PARAMETER": address,
	})
	asked := false
	err := runBounded(t, &syncBuffer{}, func(context.Context, string) (string, error) {
		asked = true
		return address, nil
	})
	if err == nil || asked {
		t.Fatalf("run() = %v (parameter store asked: %v), want a refusal before any fetch", err, asked)
	}
	assertNoMarker(t, "the error", err.Error())
}

func TestRun_ErrorsNeverContainAnyPartOfTheFetchedAddress(t *testing.T) {
	cases := map[string]string{
		"no scheme":   markUser + ":" + markPass + "@" + markHost + ":5432/" + markDB + "?password=" + markQuery,
		"pgx rejects": closedAddress(t, "?sslmode=bogus&password="+markQuery),
		"unparseable": "postgres://" + markUser + ":" + markPass + " x@" + markHost + "/" + markDB +
			"?password=" + markQuery,
		"bad timeout":  closedAddress(t, "?connect_timeout=x"+markQuery),
		"empty":        "",
		"read failure": "",
	}
	for name, address := range cases {
		t.Run(name, func(t *testing.T) {
			var readErr error
			if name == "read failure" {
				readErr = errors.New("access denied")
			}
			setEnv(t, map[string]string{
				"LOG_LEVEL": "debug", "API_PORT": fmt.Sprint(freePort(t)), "DATABASE_URL_PARAMETER": paramName,
			})
			console := captureConsole(t)
			logs := &syncBuffer{}
			err := runBounded(t, logs, fakeParameter(paramName, address, readErr))
			if err == nil {
				t.Fatal("run() = nil error, want a startup failure")
			}
			assertNoMarker(t, "the error", err.Error())
			assertNoMarker(t, "the log", logs.String())
			assertNoMarker(t, "stdout and stderr", console())
		})
	}
}

// A failing run must still name the parameter, so the failure can be fixed.
func TestRun_ReadFailureNamesTheParameter(t *testing.T) {
	setEnv(t, map[string]string{
		"LOG_LEVEL": "debug", "API_PORT": fmt.Sprint(freePort(t)), "DATABASE_URL_PARAMETER": paramName,
	})
	err := runBounded(t, &syncBuffer{}, func(context.Context, string) (string, error) {
		return "", errors.New("parameter " + paramName + ": read failed")
	})
	if err == nil || !strings.Contains(err.Error(), paramName) {
		t.Fatalf("run() = %v, want an error naming %s", err, paramName)
	}
}

func apiEnv(t *testing.T, vars map[string]string) error {
	t.Helper()
	clearEnv(t)
	for k, v := range vars {
		t.Setenv(k, v)
	}
	_, err := config.Load(requiredSettings...)
	return err
}

// The API needs exactly LOG_LEVEL, API_PORT, AUTH_MODE, one database source, the two profile limits, the
// AI and cost limits and the three public addresses (the OAuth redirects and metadata are built from them);
// the Cognito pair only under aws.
func TestRequiredSettings_AreExactlyWhatTheAPIUses(t *testing.T) {
	good := map[string]string{
		"LOG_LEVEL": "info", "API_PORT": "8080", "AUTH_MODE": "dev", "DATABASE_URL_PARAMETER": paramName,
		"PROFILE_CV_COOLDOWN_DAYS": "30", "PROFILE_CORRECTION_WINDOW_HOURS": "24",
		"AI_MONTHLY_BUDGET_USD": "3", "COST_CEILING_USD": "10", "COST_ALERT_USD": "5",
		"SITE_URL": "https://site.example.test", "API_URL": "https://api.example.test",
		"MCP_URL": "https://mcp.example.test/mcp", "ADMIN_TOTP_KEY_PARAMETER": "/t/admin_totp_key",
	}
	if err := apiEnv(t, good); err != nil {
		t.Fatalf("Load() = %v with only the AWS settings, want nil (the API must not need anything else)", err)
	}
	for _, drop := range []string{
		"LOG_LEVEL", "API_PORT", "AUTH_MODE", "DATABASE_URL_PARAMETER",
		"PROFILE_CV_COOLDOWN_DAYS", "PROFILE_CORRECTION_WINDOW_HOURS",
		"AI_MONTHLY_BUDGET_USD", "COST_CEILING_USD", "COST_ALERT_USD", "SITE_URL", "API_URL", "MCP_URL",
		"ADMIN_TOTP_KEY_PARAMETER",
	} {
		m := map[string]string{}
		for k, v := range good {
			if k != drop {
				m[k] = v
			}
		}
		if err := apiEnv(t, m); err == nil {
			t.Errorf("Load() = nil without %s, want an error", drop)
		}
	}
	//nolint:gosec // fake fixture credentials for a test, never real (C-010)
	both := map[string]string{
		"LOG_LEVEL": "info", "API_PORT": "8080", "AUTH_MODE": "dev", "DATABASE_URL_PARAMETER": paramName,
		"DATABASE_URL":             "postgres://u:p@localhost/db",
		"PROFILE_CV_COOLDOWN_DAYS": "30", "PROFILE_CORRECTION_WINDOW_HOURS": "24",
		"AI_MONTHLY_BUDGET_USD": "3", "COST_CEILING_USD": "10", "COST_ALERT_USD": "5",
		"SITE_URL": "https://site.example.test", "API_URL": "https://api.example.test",
		"MCP_URL": "https://mcp.example.test/mcp",
	}
	if err := apiEnv(t, both); err == nil {
		t.Error("Load() = nil with both database settings, want an error")
	}
}

// Dev sign-in never calls an identity provider; AWS sign-in deletes in the one configured pool. No network: the
// client is only built.
func TestNewDeleter_PicksByAuthMode(t *testing.T) {
	dev, err := newDeleter(context.Background(), &config.Config{AuthMode: config.AuthModeDev})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := dev.(identity.Noop); !ok {
		t.Fatalf("dev deleter = %T, want identity.Noop", dev)
	}

	aws, err := newDeleter(context.Background(), &config.Config{
		AuthMode: config.AuthModeAWS, CognitoUserPoolID: "us-east-2_Example",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := aws.(*identity.Cognito); !ok {
		t.Fatalf("aws deleter = %T, want *identity.Cognito", aws)
	}
}

func TestNewMailer_SMTPOnlyWhenAHostIsSet(t *testing.T) {
	if _, ok := newMailer(&config.Config{}).(mailer.Noop); !ok {
		t.Fatal("no SMTP_HOST must give the no-op mailer")
	}
	if _, ok := newMailer(&config.Config{SMTPHost: "localhost", SMTPPort: 1025}).(*mailer.SMTPMailer); !ok {
		t.Fatal("SMTP_HOST must give the SMTP mailer")
	}
}

func (r *recordingDeleter) DeleteIdentity(_ context.Context, username string) error {
	r.usernames = append(r.usernames, username)
	return nil
}

func addTombstone(t *testing.T, pool *pgxpool.Pool, sub string, age time.Duration) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		"INSERT INTO deleted_subjects (cognito_sub, deleted_at) VALUES ($1, now() - $2::interval)", sub, age.String())
	if err != nil {
		t.Fatalf("insert tombstone: %v", err)
	}
}

func tombstoned(t *testing.T, pool *pgxpool.Pool, sub string) bool {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM deleted_subjects WHERE cognito_sub = $1", sub).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n == 1
}

// ID_TOKEN_TTL_MINUTES must reach BOTH the account service (purge) and the sign-in side (re-creation check). The
// value 7 matches neither a zero, the sign-in default (60), nor any round literal, so a wrong wiring on either side
// fails here.
func TestAccountWiring_TombstoneTTLIsTheIDTokenLifetimeOnBothSides(t *testing.T) {
	dsn := migratedTestDB(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	cfg := &config.Config{IDTokenTTLMinutes: 7}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	accounts := authAccounts(cfg, pool, auth.Uncapped{}, logger)
	deleter := &recordingDeleter{}
	svc := newAccountService(cfg, pool, deleter, mailer.Noop{}, logger)

	// Account service: the new tombstone is kept (TTL 0 would purge it in the same transaction), an 8-minute one is
	// purged (a longer TTL keeps it) and a 6-minute one is kept (a shorter TTL purges it).
	u, err := accounts.Resolve(ctx, auth.Claims{Subject: "sub-a", Email: "a@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	addTombstone(t, pool, "old", 8*time.Minute)
	addTombstone(t, pool, "recent", 6*time.Minute)
	if err = svc.Delete(ctx, auth.Identity{UserID: u.ID.Bytes, Subject: "sub-a", Username: "user-a"}); err != nil {
		t.Fatal(err)
	}
	if !tombstoned(t, pool, "sub-a") || tombstoned(t, pool, "old") || !tombstoned(t, pool, "recent") {
		t.Fatalf("service TTL wrong: sub-a=%v old=%v recent=%v",
			tombstoned(t, pool, "sub-a"), tombstoned(t, pool, "old"), tombstoned(t, pool, "recent"))
	}
	if len(deleter.usernames) != 1 || deleter.usernames[0] != "user-a" {
		t.Fatalf("deleter got %v, want the token's username", deleter.usernames)
	}

	// Sign-in side: a 6-minute tombstone still blocks re-creation; a 30-minute one (past 7, within the 60 default)
	// does not.
	addTombstone(t, pool, "sub-c", 6*time.Minute)
	if _, err = accounts.Resolve(
		ctx,
		auth.Claims{Subject: "sub-c", Email: "c@example.com"},
	); !errors.Is(
		err,
		auth.ErrAccountDeleted,
	) {
		t.Fatalf("recent tombstone: err = %v, want ErrAccountDeleted", err)
	}
	addTombstone(t, pool, "sub-b", 30*time.Minute)
	if _, err = accounts.Resolve(ctx, auth.Claims{Subject: "sub-b", Email: "b@example.com"}); err != nil {
		t.Fatalf("expired tombstone must allow sign-up, got %v", err)
	}
}

// The grant routes are served by the real service in the API's own wiring (WithAIGrants in serviceOptions), not 501.
func TestAIGrant_IsWiredToTheRealService(t *testing.T) {
	w := newAddedJobsWorld(t)
	admin := uuid.New()

	if _, err := w.pool.Exec(context.Background(),
		"INSERT INTO users (id, email) VALUES ($1, $2)", admin, "admin@example.test"); err != nil {
		t.Fatal(err)
	}

	path := "/v1/admin/users/" + w.a.String() + "/ai-grant"

	w.as(w.a)

	if code, _ := w.do(http.MethodPut, path, `{}`); code != http.StatusForbidden {
		t.Fatalf("a user session: %d, want 403", code)
	}

	w.who = auth.Identity{UserID: admin, Method: auth.MethodSession, Admin: true, Status: auth.StatusActive}

	if code, _ := w.do(http.MethodPut, path, `{"note":"vouched"}`); code != http.StatusNoContent {
		t.Fatalf("an admin PUT: %d, want 204 (501 means the service is not wired)", code)
	}

	var grants, audits int
	if err := w.pool.QueryRow(context.Background(),
		"SELECT (SELECT count(*) FROM ai_grants WHERE user_id = $1), "+
			"(SELECT count(*) FROM admin_audit WHERE action = 'users.ai_grant' AND target_id = $2)",
		w.a, w.a.String()).Scan(&grants, &audits); err != nil || grants != 1 || audits != 1 {
		t.Fatalf("after the grant: %d grants, %d audit rows (%v)", grants, audits, err)
	}

	if code, _ := w.do(http.MethodDelete, path, ``); code != http.StatusNoContent {
		t.Fatalf("an admin DELETE: %d, want 204", code)
	}
}
