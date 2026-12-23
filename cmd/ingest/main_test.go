package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/ingest/pass"
)

//nolint:gosec // fake fixture value for a test, never real (C-010)
const resolvedURL = "postgres://u:s3cr3t-value@db.example:5432/app"

// setEnv clears every setting the program can read, so a developer's .env
// (which make test exports) cannot change the result, then sets only vars.
func setEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	for _, k := range config.Keys() {
		t.Setenv(k, "")
	}
	// The exchange-rate address is not a config key; a developer's .env must never make a test reach the ECB.
	t.Setenv(fxSourceURLKey, "")

	for k, v := range vars {
		t.Setenv(k, v)
	}
}

func ingestEnv() map[string]string {
	//nolint:gosec // fake fixture credentials for a test, never real (C-010)
	return map[string]string{
		"DATABASE_URL": "postgres://u:p@localhost:5432/db", "LOG_LEVEL": "info",
	}
}

func noParameter(context.Context, string) (string, error) {
	return "", errors.New("no parameter store in tests")
}

func TestRequiredSettings_AreExactlyWhatIngestUses(t *testing.T) {
	setEnv(t, ingestEnv())
	if _, err := loadConfig(); err != nil {
		t.Fatalf("Load() = %v with only DATABASE_URL and LOG_LEVEL, want nil", err)
	}
	for _, drop := range []string{"DATABASE_URL", "LOG_LEVEL"} {
		env := ingestEnv()
		delete(env, drop)
		setEnv(t, env)
		_, err := loadConfig()
		if err == nil || !strings.Contains(err.Error(), drop) {
			t.Errorf("Load() without %s = %v, want an error naming it", drop, err)
		}
	}
}

// The database address may come from the parameter store instead of DATABASE_URL.
func TestRequiredSettings_ParameterAloneStartsIngest(t *testing.T) {
	env := ingestEnv()
	delete(env, "DATABASE_URL")
	env["DATABASE_URL_PARAMETER"] = "/techlatam/dev/database-url"
	setEnv(t, env)
	if _, err := loadConfig(); err != nil {
		t.Fatalf("Load() = %v with DATABASE_URL_PARAMETER, want nil", err)
	}
}

func logCapture(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func paramConfig(t *testing.T) *config.Config {
	t.Helper()
	env := ingestEnv()
	delete(env, "DATABASE_URL")
	env["DATABASE_URL_PARAMETER"] = "/techlatam/dev/database-url"
	setEnv(t, env)
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestResolveDatabaseURL_NeverLogsValue(t *testing.T) {
	buf := logCapture(t)
	cfg := paramConfig(t)
	read := func(context.Context, string) (string, error) { return resolvedURL, nil }
	if err := cfg.ResolveDatabaseURL(context.Background(), read); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "s3cr3t") || strings.Contains(buf.String(), resolvedURL) {
		t.Fatalf("log output contains the database address: %s", buf)
	}
}

func TestResolveDatabaseURL_FailureNamesParameterNotValue(t *testing.T) {
	buf := logCapture(t)
	cfg := paramConfig(t)
	read := func(context.Context, string) (string, error) { return resolvedURL, errors.New("boom") }
	err := cfg.ResolveDatabaseURL(context.Background(), read)
	if err == nil || !strings.Contains(err.Error(), "/techlatam/dev/database-url") {
		t.Fatalf("err = %v, want it to name the parameter", err)
	}
	if strings.Contains(err.Error()+buf.String(), "s3cr3t") {
		t.Fatalf("error or log contains the database address: %v %s", err, buf)
	}
}

func TestResolveDatabaseURL_BadValueNeverLeaks(t *testing.T) {
	buf := logCapture(t)
	cfg := paramConfig(t)
	read := func(context.Context, string) (string, error) { return "s3cr3t not a url", nil }
	err := cfg.ResolveDatabaseURL(context.Background(), read)
	if err == nil || strings.Contains(err.Error()+buf.String(), "s3cr3t") {
		t.Fatalf("err = %v log = %s, want an error without the value", err, buf)
	}
}

// -source narrows the pass to one source; without it every enabled source runs.
func TestParseFlags_SourceNarrowsThePass(t *testing.T) {
	for args, want := range map[string]string{"": "", "-source lever": "lever"} {
		opts, err := parseFlags(strings.Fields(args), io.Discard)
		if err != nil || opts.Only != want {
			t.Errorf("parseFlags(%q) = %+v, %v; want Only %q", args, opts, err, want)
		}
	}
	if _, err := parseFlags([]string{"-nonsense"}, io.Discard); err == nil {
		t.Error("an unknown flag was accepted")
	}
}

// run hands the pass the receipt retention the configuration holds (v1-26 FR-006): drop that line and the purge never
// runs in production, with every other test still green.
func TestRun_HandsThePassTheConfiguredReceiptRetention(t *testing.T) {
	cases := map[string]int{"": 1095, "730": 730}
	for value, want := range cases {
		t.Run("CONSENT_RECEIPT_RETENTION_DAYS="+value, func(t *testing.T) {
			env := ingestEnv()
			env["CONSENT_RECEIPT_RETENTION_DAYS"] = value
			setEnv(t, env)

			var got pass.Options
			previous := passRun
			passRun = func(_ context.Context, _ *pgxpool.Pool, _ io.Writer, opts pass.Options) error {
				got = opts
				return nil
			}
			t.Cleanup(func() { passRun = previous })

			if err := run(context.Background(), noParameter, pass.Options{Only: "lever"}); err != nil {
				t.Fatalf("run = %v", err)
			}
			if got.ReceiptRetentionDays != want || got.Only != "lever" {
				t.Errorf("the pass got %+v, want %d retention days and the source kept", got, want)
			}
		})
	}
}
