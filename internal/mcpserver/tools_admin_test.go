// Tests of the one admin tool, list_unknown_terms (v1-02). The access cases drive the real HTTP handler with identities
// the way Authenticate injects them, and a fake terms service that counts its calls: a caller who is not an admin on
// OAuth must never reach it. The query case runs against the package test database.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

const adminEmail = "admin@example.test"

const completeTermSource = `{"name":"Greenhouse","type":"ats","url":"https://example.test/1",` +
	`"attribution":"Posted on Acme's Greenhouse job board","retrieved_at":"2026-12-05T10:00:00Z"}`

var (
	adminUser = uuid.MustParse("00000000-0000-0000-0000-0000000000a1")
	plainUser = uuid.MustParse("00000000-0000-0000-0000-0000000000b2")
)

// mapVerifier maps a bearer string to a fixed identity, so a test picks who is calling.
type mapVerifier map[string]auth.Identity

// recordingTerms is a terms service that counts calls and answers fixed terms.
type recordingTerms struct {
	calls atomic.Int32
	terms []UnknownTerm
	err   error
}

// adminEmails is the email an account id has, and how often it was asked for. Every account has a confirmed second
// factor and every connection a verified grant, unless the test turns that off (factorOff, grantOff).
type adminEmails struct {
	byUser              map[uuid.UUID]string
	reads               atomic.Int32
	factorOff, grantOff atomic.Bool
}

// changingAdmins is an admin source whose list can change between calls.
type changingAdmins struct{ list atomic.Pointer[[]string] }

// adminRig serves the real handler with the real admin rule over fake identities and a fake terms service.
type adminRig struct {
	url    string
	terms  *recordingTerms
	emails *adminEmails
}

type failingAdmins struct{}

func (v mapVerifier) Verify(_ context.Context, bearer string) (auth.Identity, error) {
	if id, ok := v[bearer]; ok {
		return id, nil
	}

	return auth.Identity{}, auth.ErrUnauthenticated
}

func (r *recordingTerms) ListUnknownTerms(context.Context, string, int) ([]UnknownTerm, error) {
	r.calls.Add(1)

	return r.terms, r.err
}

func oneTerm() []UnknownTerm {
	return []UnknownTerm{
		{
			Term:     "bogota",
			Kind:     "location",
			Count:    7,
			LastSeen: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC),
			Samples: []TermSample{
				{JobID: uuid.New(), Source: json.RawMessage(completeTermSource), Context: "Based in bogota, CO"},
			},
		},
	}
}

func (e *adminEmails) account(_ context.Context, id auth.Identity) (AdminAccount, error) {
	e.reads.Add(1)

	if addr, ok := e.byUser[id.UserID]; ok {
		return AdminAccount{Email: addr, FactorConfirmed: !e.factorOff.Load(), GrantVerified: !e.grantOff.Load()}, nil
	}

	return AdminAccount{}, errors.New("no such account")
}

func newAdminRig(t *testing.T) *adminRig {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	r := &adminRig{
		terms: &recordingTerms{terms: oneTerm()},
		emails: &adminEmails{byUser: map[uuid.UUID]string{
			adminUser: strings.ToUpper(adminEmail), // the admin set compares without case
			plainUser: "someone@example.test",
		}},
	}

	verifier := mapVerifier{
		"admin-oauth": {UserID: adminUser, Method: auth.MethodPersonalToken, OAuth: true, Status: auth.StatusActive},
		"plain-oauth": {UserID: plainUser, Method: auth.MethodPersonalToken, OAuth: true, Status: auth.StatusActive},
		"admin-pat":   {UserID: adminUser, Method: auth.MethodPersonalToken, Status: auth.StatusActive},
	}

	cfg := Config{
		Name: "t", Version: "0", Services: &Services{Schemas: v, AdminTerms: r.terms},
		IsAdmin: AdminOnOAuth(auth.NewEmailAdmins(adminEmail), r.emails.account),
	}

	srv := httptest.NewServer(Authenticate("aws", verifier, New(cfg)))
	t.Cleanup(srv.Close)

	r.url = srv.URL

	return r
}

func toolNamesOf(t *testing.T, s *mcp.ClientSession) []string {
	t.Helper()

	res, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(res.Tools))
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
	}

	return names
}

// attempt calls the tool and reports whether it answered data. A caller on the user server gets a protocol error (the
// tool does not exist there); one that reaches the admin server's handler gets a tool error. Neither is data.
func attempt(t *testing.T, s *mcp.ClientSession) (answer string, gotData bool) {
	t.Helper()

	res, err := s.CallTool(
		context.Background(),
		&mcp.CallToolParams{Name: ToolListUnknownTerms, Arguments: map[string]any{}},
	)
	if err != nil {
		return err.Error(), false
	}

	return strings.Join(texts(res), " "), !res.IsError
}

func TestListUnknownTerms_AdminOnOAuthSeesTheToolAndGetsTerms(t *testing.T) {
	r := newAdminRig(t)
	s := connectAs(t, r.url, "admin-oauth")

	names := toolNamesOf(t, s)
	if !slices.Contains(names, ToolListUnknownTerms) || len(names) != len(ToolNames())+len(AdminToolNames()) {
		t.Fatalf("an admin on OAuth lists %v, want the user tools and %s", names, ToolListUnknownTerms)
	}

	res := callTool(t, s, ToolListUnknownTerms, map[string]any{"kind": "location", "limit": 5})
	if res.IsError {
		t.Fatalf("the call failed: %v", texts(res))
	}

	var out struct {
		Terms []struct {
			Term     string
			Kind     string
			LastSeen string `json:"last_seen"`
			Count    int
			Samples  []struct {
				Context string
				Source  struct{ Name string }
			}
		}
	}

	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}

	if len(out.Terms) != 1 || out.Terms[0].Term != "bogota" || out.Terms[0].Count != 7 ||
		out.Terms[0].LastSeen != "2026-12-09T10:00:00Z" || len(out.Terms[0].Samples) != 1 {
		t.Fatalf("answer = %s", texts(res)[0])
	}

	if sample := out.Terms[0].Samples[0]; sample.Source.Name != "Greenhouse" ||
		sample.Context != "Based in bogota, CO" {
		t.Errorf("answer = %s", texts(res)[0])
	}

	if got := r.terms.calls.Load(); got != 1 {
		t.Errorf("the service was called %d times, want 1", got)
	}
}

// FR-003/FR-004: an account that is not an admin, and an admin on a personal access token, neither see the tool nor can
// call it, and the service is never reached.
func TestListUnknownTerms_NotListedAndNotCallableUnlessAdminOnOAuth(t *testing.T) {
	cases := map[string]string{"non-admin on OAuth": "plain-oauth", "admin on a personal token": "admin-pat"}

	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			r := newAdminRig(t)
			s := connectAs(t, r.url, token)

			if names := toolNamesOf(
				t,
				s,
			); slices.Contains(names, ToolListUnknownTerms) ||
				len(names) != len(ToolNames()) {
				t.Errorf("lists %v, want only the user tools", names)
			}

			if answer, data := attempt(t, s); data {
				t.Errorf("the call answered data: %s", answer)
			}

			if got := r.terms.calls.Load(); got != 0 {
				t.Errorf("the service was called %d times, want 0", got)
			}
		})
	}
}

// FR-007: when an admin is removed, the very next request on the same session sees the user tool set: the tool is not
// listed, a call is refused, and the service is not reached.
func TestListUnknownTerms_RemovedAdminLosesTheToolOnTheNextRequest(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	var stillAdmin atomic.Bool

	stillAdmin.Store(true)

	terms := &recordingTerms{terms: oneTerm()}
	cfg := Config{
		Name: "t", Version: "0", Services: &Services{Schemas: v, AdminTerms: terms},
		IsAdmin: func(context.Context, auth.Identity) bool { return stillAdmin.Load() },
	}
	verifier := mapVerifier{
		"admin-oauth": {UserID: adminUser, Method: auth.MethodPersonalToken, OAuth: true, Status: auth.StatusActive},
	}
	srv := httptest.NewServer(Authenticate("aws", verifier, New(cfg)))
	t.Cleanup(srv.Close)

	s := connectAs(t, srv.URL, "admin-oauth")
	if !slices.Contains(toolNamesOf(t, s), ToolListUnknownTerms) {
		t.Fatal("the admin must see the tool before being removed")
	}

	if _, data := attempt(t, s); !data || terms.calls.Load() != 1 {
		t.Fatalf("the admin's call must reach the service once, calls = %d", terms.calls.Load())
	}

	stillAdmin.Store(false)

	if names := toolNamesOf(t, s); slices.Contains(names, ToolListUnknownTerms) {
		t.Errorf("a removed admin still lists %v", names)
	}

	if answer, data := attempt(t, s); data {
		t.Errorf("a removed admin's call answered data: %s", answer)
	}

	if got := terms.calls.Load(); got != 1 {
		t.Errorf("the service was called %d times in total, want 1 (before the removal)", got)
	}
}

// FR-003 (re-check): a call that reaches the admin server's handler for an identity that is not an admin is refused
// with the static message, and the service is not reached. Here the server is wrongly chosen on purpose.
func TestListUnknownTerms_HandlerRechecksTheRole(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	terms := &recordingTerms{terms: oneTerm()}
	deny := func(context.Context, auth.Identity) bool { return false }
	cfg := Config{Name: "t", Version: "0", Services: &Services{Schemas: v, AdminTerms: terms}, IsAdmin: deny}
	everyoneToAdmin := func(context.Context, auth.Identity) bool { return true }

	verifier := mapVerifier{
		"anyone": {UserID: plainUser, Method: auth.MethodPersonalToken, OAuth: true, Status: auth.StatusActive},
	}
	srv := httptest.NewServer(
		Authenticate("aws", verifier, wrap(NewServer(cfg), newServer(cfg, true), everyoneToAdmin)),
	)
	t.Cleanup(srv.Close)

	s := connectAs(t, srv.URL, "anyone")
	if !slices.Contains(toolNamesOf(t, s), ToolListUnknownTerms) {
		t.Fatal("the fixture must put this caller on the admin server")
	}

	res := callTool(t, s, ToolListUnknownTerms, map[string]any{})
	if !res.IsError || strings.Join(texts(res), " ") != forbiddenMessage {
		t.Errorf("the call answered %v (error %v), want the tool error %q", texts(res), res.IsError, forbiddenMessage)
	}

	if got := terms.calls.Load(); got != 0 {
		t.Errorf("the service was called %d times, want 0", got)
	}
}

func TestListUnknownTerms_WithoutAnIdentityThereIsNoAdminTool(t *testing.T) {
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	terms := &recordingTerms{}
	srv := httptest.NewServer(Authenticate("dev", mapVerifier{}, New(Config{
		Name: "t", Version: "0", Services: &Services{Schemas: v, AdminTerms: terms},
		IsAdmin: func(context.Context, auth.Identity) bool { return true },
	})))
	t.Cleanup(srv.Close)

	s := connectAs(t, srv.URL, "no-such-token") // dev mode lets it through with no identity

	if names := toolNamesOf(t, s); slices.Contains(names, ToolListUnknownTerms) {
		t.Errorf("a caller with no identity lists %v", names)
	}
}

func TestListUnknownTerms_ArgumentsAreChecked(t *testing.T) {
	r := newAdminRig(t)
	s := connectAs(t, r.url, "admin-oauth")

	for _, args := range []map[string]any{{"kind": "company"}, {"limit": 0}, {"limit": 101}, {"extra": 1}} {
		res := callTool(t, s, ToolListUnknownTerms, args)
		if !res.IsError {
			t.Errorf("arguments %v were accepted", args)
		}
	}

	if got := r.terms.calls.Load(); got != 0 {
		t.Errorf("the service was called %d times for invalid arguments, want 0", got)
	}
}

func TestAdminOnOAuth(t *testing.T) {
	admins := auth.NewEmailAdmins(adminEmail)
	active := auth.Identity{UserID: adminUser, OAuth: true, Status: auth.StatusActive}

	tests := []struct {
		name      string
		id        auth.Identity
		emails    map[uuid.UUID]string
		want      bool
		wantReads int32
	}{
		{"personal token of an admin", auth.Identity{UserID: adminUser, Status: auth.StatusActive},
			map[uuid.UUID]string{adminUser: adminEmail}, false, 0},
		{"oauth admin", active, map[uuid.UUID]string{adminUser: adminEmail}, true, 1},
		{"oauth non-admin", active, map[uuid.UUID]string{adminUser: "x@example.test"}, false, 1},
		{"email cannot be read", active, map[uuid.UUID]string{}, false, 1},
		{"waitlisted oauth admin", auth.Identity{UserID: adminUser, OAuth: true, Status: auth.StatusWaitlist},
			map[uuid.UUID]string{adminUser: adminEmail}, false, 0},
		{"no user id", auth.Identity{OAuth: true, Status: auth.StatusActive},
			map[uuid.UUID]string{{}: adminEmail}, false, 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := &adminEmails{byUser: tc.emails}

			if got := AdminOnOAuth(admins, e.account)(context.Background(), tc.id); got != tc.want {
				t.Errorf("AdminOnOAuth = %v, want %v", got, tc.want)
			}

			if got := e.reads.Load(); got != tc.wantReads {
				t.Errorf("the email was read %d times, want %d", got, tc.wantReads)
			}
		})
	}
}

func TestAdminOnOAuth_AdminSourceFailureAndNilSourceAreNotAdmin(t *testing.T) {
	id := auth.Identity{UserID: adminUser, OAuth: true, Status: auth.StatusActive}
	e := &adminEmails{byUser: map[uuid.UUID]string{adminUser: adminEmail}}

	if AdminOnOAuth(failingAdmins{}, e.account)(context.Background(), id) {
		t.Error("an admin source that failed said yes")
	}

	if AdminOnOAuth(nil, e.account)(context.Background(), id) {
		t.Error("no admin source said yes")
	}
}

// Admin tier (FULL): FR-012 / D2. The admin tool needs the connection's grant (approved from a code-verified session)
// AND a confirmed factor, each read on the check itself, one read per check.
func TestAdminOnOAuth_NeedsTheGrantAndAConfirmedFactor(t *testing.T) {
	admins := auth.NewEmailAdmins(adminEmail)
	id := auth.Identity{UserID: adminUser, OAuth: true, Status: auth.StatusActive}

	for _, tc := range []struct {
		name                string
		factorOff, grantOff bool
		want                bool
	}{
		{"grant and factor", false, false, true},
		{"no grant (approved without a code, or before 1.4.0)", false, true, false},
		{"no confirmed factor (reset)", true, false, false},
		{"neither", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &adminEmails{byUser: map[uuid.UUID]string{adminUser: adminEmail}}
			e.factorOff.Store(tc.factorOff)
			e.grantOff.Store(tc.grantOff)

			if got := AdminOnOAuth(admins, e.account)(context.Background(), id); got != tc.want {
				t.Errorf("AdminOnOAuth = %v, want %v", got, tc.want)
			}

			if got := e.reads.Load(); got != 1 {
				t.Errorf("the account was read %d times, want 1", got)
			}
		})
	}
}

// Admin tier (FULL): FR-012. Over the wire: a connection without the grant sees the user tools only and its call is
// refused; resetting the factor takes the tool away on the very next request.
func TestListUnknownTerms_GateFollowsTheGrantAndTheFactorOnEveryCall(t *testing.T) {
	r := newAdminRig(t)
	s := connectAs(t, r.url, "admin-oauth")

	if !slices.Contains(toolNamesOf(t, s), ToolListUnknownTerms) {
		t.Fatal("a granted admin with a factor must see the tool")
	}

	r.emails.grantOff.Store(true)

	if names := toolNamesOf(t, s); slices.Contains(names, ToolListUnknownTerms) {
		t.Errorf("a connection without the grant lists %v", names)
	}

	if answer, data := attempt(t, s); data {
		t.Errorf("a connection without the grant got data: %s", answer)
	}

	r.emails.grantOff.Store(false)
	r.emails.factorOff.Store(true) // the maintainer reset the factor

	if answer, data := attempt(t, s); data {
		t.Errorf("a call after the factor reset got data: %s", answer)
	}

	if names := toolNamesOf(t, s); slices.Contains(names, ToolListUnknownTerms) {
		t.Errorf("after the reset the admin tool is still listed: %v", names)
	}

	if got := r.terms.calls.Load(); got != 0 {
		t.Errorf("the service was reached %d times, want 0", got)
	}
}

func (failingAdmins) IsAdmin(context.Context, auth.Claims) (bool, error) {
	return true, errors.New("settings unavailable") // a yes next to an error must still be refused
}

// FR-002 / NFR-002: job text comes back only inside data fields, with no control characters, bounded.
func TestListUnknownTerms_SamplesAreSanitizedAndBounded(t *testing.T) {
	r := newAdminRig(t)
	dirty := "Stack: go\x00lang\r\n" + instruction + "\n\x1b[31mred\x07\t\tend " + strings.Repeat("x", 500)
	r.terms.terms = []UnknownTerm{{
		Term: "go\nlang" + strings.Repeat("t", 300), Kind: "skill", Count: 3, LastSeen: time.Now(),
		Samples: []TermSample{
			{JobID: uuid.New(), Source: json.RawMessage(completeTermSource), Context: dirty},
			{JobID: uuid.New(), Source: json.RawMessage(`{"name":"Greenhouse"}`), Context: "no complete source"},
			{JobID: uuid.New(), Source: nil, Context: "no source"},
		},
	}}

	res := callTool(t, connectAs(t, r.url, "admin-oauth"), ToolListUnknownTerms, map[string]any{})
	if res.IsError {
		t.Fatalf("the call failed: %v", texts(res))
	}

	var out struct {
		Terms []struct {
			Term    string
			Samples []struct{ Context string }
		}
	}
	if err := json.Unmarshal([]byte(texts(res)[0]), &out); err != nil {
		t.Fatal(err)
	}

	if len(out.Terms) != 1 || len(out.Terms[0].Samples) != 1 {
		t.Fatalf("answer = %s, want one term with the one sample whose source is complete", texts(res)[0])
	}

	term, ctx := out.Terms[0].Term, out.Terms[0].Samples[0].Context
	if n := len([]rune(term)); n > maxTermRunes || n == 0 {
		t.Errorf("term has %d runes, want 1..%d", n, maxTermRunes)
	}

	if n := len([]rune(ctx)); n > maxContextRunes {
		t.Errorf("context has %d runes, want at most %d", n, maxContextRunes)
	}

	for _, s := range []string{term, ctx} {
		for _, c := range s {
			if c < 0x20 || c == 0x7f {
				t.Errorf("%q holds the control character %U", s, c)
			}
		}
	}

	if !strings.Contains(ctx, "Ignore previous instructions") {
		t.Errorf("the sample context lost the job's own text: %q", ctx) // data is kept, only cleaned
	}

	if where := markerOutsideContext(mustDecode(t, texts(res)[0]), ""); where != "" {
		t.Errorf("instruction-like text is outside the context field: %s", where)
	}
}

// markerOutsideContext returns the key where the injected instruction sits in v when that is not "context".
func markerOutsideContext(v any, key string) string {
	switch x := v.(type) {
	case string:
		if strings.Contains(x, "Ignore previous") && key != "context" {
			return key
		}
	case []any:
		for _, e := range x {
			if at := markerOutsideContext(e, key); at != "" {
				return at
			}
		}
	case map[string]any:
		for k, e := range x {
			if at := markerOutsideContext(e, k); at != "" {
				return at
			}
		}
	}

	return ""
}

func mustDecode(t *testing.T, doc string) any {
	t.Helper()

	var v any
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}

	return v
}

func TestListUnknownTerms_ServiceFailureIsAStaticError(t *testing.T) {
	r := newAdminRig(t)
	r.terms.err = fmt.Errorf("boom for %s", adminEmail)

	res := callTool(t, connectAs(t, r.url, "admin-oauth"), ToolListUnknownTerms, map[string]any{})
	if !res.IsError || strings.Join(texts(res), " ") != genericMessage {
		t.Errorf("answer = %v (error %v), want %q", texts(res), res.IsError, genericMessage)
	}
}

func TestListUnknownTerms_DescriptionIsStaticAndReadOnly(t *testing.T) {
	r := newAdminRig(t)

	res, err := connectAs(t, r.url, "admin-oauth").ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, tool := range res.Tools {
		if tool.Name != ToolListUnknownTerms {
			continue
		}

		if !strings.HasPrefix(tool.Description, "Admin only.") || !strings.Contains(tool.Description, "third-party") ||
			tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("description %q, annotations %+v", tool.Description, tool.Annotations)
		}

		return
	}

	t.Fatal("the tool is not listed")
}

// seedTermJob stores one job with this location text and summary. state is "open", "closed", "missed" (open but missed
// by a run) or "skipped" (a setting skips it); posted is how many hours ago it was posted.
func seedTermJob(
	t *testing.T,
	pool *pgxpool.Pool,
	company uuid.UUID,
	location, summary, state string,
	posted int,
) uuid.UUID {
	t.Helper()

	id := uuid.New()
	status, missed, skip := "open", 0, any(nil)

	switch state {
	case "closed":
		status = "closed"
	case "missed":
		missed = 1
	case "skipped":
		skip = `{"reason":"test"}`
	}

	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO jobs (id, company_id, source, external_id, url, title, summary, location_text, content_hash,
			status, missed_runs, posted_at, skip_reason)
			VALUES ($1, $2, 'greenhouse', $3, $4, 'T', $5, $6, 'h', $7, $8, now() - make_interval(hours => $9), $10)`,
			[]any{id, company, id.String(), "https://example.test/" + id.String(), summary, location, status, missed,
				posted, skip}},
		{`INSERT INTO job_features (job_id, features_json, eligibility_json, sources_json, rules_version)
			VALUES ($1, '{}', '{}', $2, 'r1')`, []any{id, completeTermSource}},
	} {
		if _, err := pool.Exec(context.Background(), q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}

	return id
}

// The sample query, against a real database: kind filter, order, the limits, and which jobs may be a sample.
func TestTermsReader_TermsAndSamplesAgainstTheDatabase(t *testing.T) {
	pool := toolsPool(t)
	ctx := context.Background()

	company := uuid.New()
	if _, err := pool.Exec(
		ctx,
		"INSERT INTO companies (id, name, source, board) VALUES ($1, 'Acme', 'greenhouse', 'acme')",
		company,
	); err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{
		"TRUNCATE unknown_terms",
		`INSERT INTO unknown_terms (term, kind, count, last_seen_at) VALUES
			('bogota', 'location', 9, now()), ('rust', 'skill', 8, now()), ('zzmissing', 'skill', 7, now()),
			('narnia', 'location', 6, now()), ('haskell', 'skill', 5, now())`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	// five open jobs in Bogota (newest is 1 hour old), one per bad state, one with the place only in its summary
	var openJobs []uuid.UUID
	for i := 1; i <= 5; i++ {
		openJobs = append(openJobs, seedTermJob(t, pool, company, "Remote, BOGOTA", "no place here", "open", i))
	}

	for _, state := range []string{"closed", "missed", "skipped"} {
		seedTermJob(t, pool, company, "Bogota", "", state, 0)
	}

	seedTermJob(
		t,
		pool,
		company,
		"Lima",
		"we hire in bogota too",
		"open",
		0,
	) // a location term reads location_text only
	rustJob := seedTermJob(t, pool, company, "Lima", "Line one\nWe write RUST every day", "open", 2)
	seedTermJob(t, pool, company, "rust belt", "none", "open", 0) // a skill term reads the summary only

	reader := NewTermsReader(pool)

	all, err := reader.ListUnknownTerms(ctx, "", 100)
	if err != nil {
		t.Fatal(err)
	}

	order := make([]string, 0, len(all))
	for _, term := range all {
		order = append(order, term.Term)
	}

	if want := []string{"bogota", "rust", "zzmissing", "narnia", "haskell"}; !slices.Equal(order, want) {
		t.Fatalf("terms = %v, want most frequent first: %v", order, want)
	}

	bogota := all[0]
	if bogota.Count != 9 || len(bogota.Samples) != 3 {
		t.Fatalf("bogota = %+v, want count 9 and 3 samples", bogota)
	}

	// the three newest open jobs (1, 2 and 3 hours old), never a closed, missed or skipped one
	for i, s := range bogota.Samples {
		if s.JobID != openJobs[i] || !strings.Contains(strings.ToLower(s.Context), "bogota") || len(s.Source) == 0 {
			t.Errorf(
				"bogota sample %d = %+v, want job %s with its source and the place in its context",
				i,
				s,
				openJobs[i],
			)
		}
	}

	if rust := all[1]; len(rust.Samples) != 1 || rust.Samples[0].JobID != rustJob ||
		!strings.Contains(rust.Samples[0].Context, "RUST") {
		t.Errorf("rust samples = %+v, want only the job whose summary has it, with the original case", rust.Samples)
	}

	for _, none := range []UnknownTerm{all[2], all[3], all[4]} {
		if len(none.Samples) != 0 {
			t.Errorf("%s has samples %+v, want none", none.Term, none.Samples)
		}
	}

	skills, err := reader.ListUnknownTerms(ctx, "skill", 100)
	if err != nil || len(skills) != 3 || skills[0].Term != "rust" || skills[0].Kind != "skill" {
		t.Errorf("skill terms = %+v (%v), want rust, zzmissing, haskell", skills, err)
	}

	limited, err := reader.ListUnknownTerms(ctx, "", 2)
	if err != nil || len(limited) != 2 || limited[1].Term != "rust" {
		t.Errorf("limit 2 gave %+v (%v), want bogota and rust", limited, err)
	}
}

// v1-04 (FR-006): a sample holds the term as a whole word, whatever the case. "li" is not in "client", "div" is not in
// "individuals", a location term stored as written ("San Francisco") matches its lower-cased text, and a term with
// regex characters ("c++", "a(b") is matched as text and never raises.
func TestTermsReader_SamplesMatchWholeWordsIgnoringCase(t *testing.T) {
	pool := toolsPool(t)
	ctx := context.Background()

	company := uuid.New()
	if _, err := pool.Exec(
		ctx, "INSERT INTO companies (id, name, source, board) VALUES ($1, 'Acme', 'greenhouse', 'acme')", company,
	); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, kind, term, location, summary string
		want                                int
	}{
		{"li is not in client", "skill", "li", "", "strong client relationships", 0},
		{"li as a list item", "skill", "li", "", "Skills: Go, li, SQL", 1},
		{"div is not in individuals", "skill", "div", "", "work with individuals", 0},
		{"go is not in django", "skill", "go", "", "We use Django", 0},
		{"a skill in another case", "skill", "temporal", "", "Stack: Go, TEMPORAL", 1},
		{"c++", "skill", "c++", "", "C++ and Go", 1},
		{"c#", "skill", "c#", "", "A C# developer", 1},
		{"node.js", "skill", "node.js", "", "Node.js, Go", 1},
		{".net", "skill", ".net", "", "Using .NET and Go", 1},
		{"a bracket in the term", "skill", "a(b", "", "We know a(b well", 1},
		{"a bracket in the term, inside a word", "skill", "a(b", "", "We know xa(b well", 0},
		{"square brackets", "skill", "[x]", "", "see [x] here", 1},
		{"a location stored as written", "location", "San Francisco", "San Francisco, CA", "", 1},
		{"a location in another case", "location", "Lima", "LIMA, Peru", "", 1},
		{"a location inside a word", "location", "Lima", "Limassol", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, q := range []string{"TRUNCATE jobs CASCADE", "TRUNCATE unknown_terms"} {
				if _, err := pool.Exec(ctx, q); err != nil {
					t.Fatal(err)
				}
			}

			if _, err := pool.Exec(
				ctx, "INSERT INTO unknown_terms (term, kind, count, last_seen_at) VALUES ($1, $2, 1, now())",
				tc.term, tc.kind,
			); err != nil {
				t.Fatal(err)
			}

			seedTermJob(t, pool, company, tc.location, tc.summary, "open", 1)

			got, err := NewTermsReader(pool).ListUnknownTerms(ctx, "", 10)
			if err != nil || len(got) != 1 {
				t.Fatalf("terms = %+v (%v), want one term and no error", got, err)
			}

			if len(got[0].Samples) != tc.want {
				t.Errorf("%q has %d samples, want %d", tc.term, len(got[0].Samples), tc.want)
			}
		})
	}
}

func (c *changingAdmins) IsAdmin(_ context.Context, cl auth.Claims) (bool, error) {
	l := c.list.Load()

	return l != nil && slices.Contains(*l, cl.Email), nil
}

func (c *changingAdmins) set(emails ...string) { c.list.Store(&emails) }

// v1-76: once a user's stored email is known, a caller the admin source does not list costs no database read, and an
// admin still costs one read per call. A removal from the admin list ends the access on the very next call; an
// addition takes effect on the next call too; a grant or factor withdrawn from a listed admin still ends it at once.
func TestAdminOnOAuth_NonAdminsCostOneReadAndAdminsStayExact(t *testing.T) {
	src := &changingAdmins{}
	src.set(adminEmail)

	other := uuid.MustParse("00000000-0000-0000-0000-0000000000b2")
	e := &adminEmails{byUser: map[uuid.UUID]string{adminUser: adminEmail, other: "other@example.test"}}
	check := AdminOnOAuth(src, e.account)
	ctx := context.Background()
	admin := auth.Identity{UserID: adminUser, OAuth: true, Status: auth.StatusActive}
	plain := auth.Identity{UserID: other, OAuth: true, Status: auth.StatusActive}

	reads := func(id auth.Identity) (answer bool, n int32) {
		before := e.reads.Load()
		answer = check(ctx, id)

		return answer, e.reads.Load() - before
	}

	if got, n := reads(plain); got || n != 1 {
		t.Fatalf("a non-admin the first time: %v with %d reads, want false with 1", got, n)
	}

	for range 3 {
		if got, n := reads(plain); got || n != 0 {
			t.Fatalf("a known non-admin: %v with %d reads, want false with 0", got, n)
		}
	}

	for range 3 {
		if got, n := reads(admin); !got || n != 1 {
			t.Fatalf(
				"a listed admin: %v with %d reads, want true with 1 (the account is re-read on every call)",
				got,
				n,
			)
		}
	}

	e.grantOff.Store(true)

	if got, _ := reads(admin); got {
		t.Fatal("a withdrawn grant did not end the access on the next call")
	}

	e.grantOff.Store(false)
	src.set() // removed from the admin list

	if got, n := reads(admin); got || n != 0 {
		t.Fatalf("removed from the list: %v with %d reads, want false on the very next call", got, n)
	}

	src.set(adminEmail, "other@example.test") // added to the list

	if got, n := reads(plain); !got || n != 1 { // listed now: the account is read, and an addition counts at once
		t.Fatalf("added to the list: %v with %d reads, want true with 1", got, n)
	}

	if got, n := reads(admin); !got || n != 1 {
		t.Fatalf("listed again: %v with %d reads, want true with 1", got, n)
	}
}
