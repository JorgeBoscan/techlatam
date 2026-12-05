package main

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/settings"
	"github.com/JorgeBoscan/techlatam/internal/settings/github"
)

const cliToken = "tok_CLI_SECRET" //nolint:gosec // a fake token for the test

type leaky struct{ token string }

// withFetch swaps the fetch seam for the test; production leaves it nil (the GitHub fetch).
func withFetch(t *testing.T, f settings.FetchFunc) {
	t.Helper()
	old := refreshFetch
	refreshFetch = f
	t.Cleanup(func() { refreshFetch = old })
}

func TestRefreshConfig_ActivatesFromTheRepoAndAudits(t *testing.T) {
	pool := freshDatabase(t)
	out, errOut := capture(t)
	t.Setenv("SETTINGS_REPO", "example-org/example-data")
	t.Setenv("SETTINGS_REF", "release/1")
	t.Setenv("SETTINGS_TOKEN", cliToken)
	var gotToken, gotRepo, gotRef string
	withFetch(t, func(_ context.Context, token, repo, ref string) (fs.FS, string, error) {
		gotToken, gotRepo, gotRef = token, repo, ref
		return os.DirFS(sampleDir), "c0ffee", nil
	})

	if code := run(context.Background(), []string{"refresh-config"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if gotToken != cliToken || gotRepo != "example-org/example-data" || gotRef != "release/1" {
		t.Errorf("fetch got %q %q %q", gotToken, gotRepo, gotRef)
	}
	if !strings.Contains(out.String(), "activated") || !strings.Contains(out.String(), "github:c0ffee") {
		t.Errorf("stdout = %q", out)
	}
	var actor, action string
	if err := pool.QueryRow(context.Background(), `SELECT actor, action FROM admin_audit`).
		Scan(&actor, &action); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(actor, "cli:") || action != "settings.refresh" {
		t.Errorf("audit actor %q action %q", actor, action)
	}
}

// Exit 3 on a fetch failure, a one-line cause, never the token or the request.
func TestRefreshConfig_AFetchFailureExits3AndNeverShowsTheToken(t *testing.T) {
	freshDatabase(t)
	_, errOut := capture(t)
	t.Setenv("SETTINGS_REPO", "example-org/example-data")
	t.Setenv("SETTINGS_TOKEN", cliToken)
	withFetch(t, func(_ context.Context, token, _, _ string) (fs.FS, string, error) {
		return nil, "", &leaky{token}
	})
	if code := run(context.Background(), []string{"refresh-config"}); code != 3 {
		t.Fatalf("exit %d, want 3; stderr %q", code, errOut)
	}
	if strings.Contains(errOut.String(), cliToken) || strings.Contains(errOut.String(), "access_token") {
		t.Errorf("stderr leaked: %q", errOut)
	}
}

func (l *leaky) Error() string        { return "GET https://x.test/?access_token=" + l.token }
func (l *leaky) Is(target error) bool { return target == github.ErrAuth }

func TestRefreshConfig_NeedsARepoAndTakesNoArguments(t *testing.T) {
	freshDatabase(t)
	_, errOut := capture(t)
	t.Setenv("SETTINGS_REPO", "")
	t.Setenv("SETTINGS_TOKEN", cliToken)
	if code := run(
		context.Background(),
		[]string{"refresh-config"},
	); code != 1 ||
		!strings.Contains(errOut.String(), "SETTINGS_REPO") {
		t.Errorf("exit %d, stderr %q: want 1 naming SETTINGS_REPO", code, errOut)
	}
	if code := run(context.Background(), []string{"refresh-config", "extra"}); code != 64 {
		t.Errorf("exit %d, want 64", code)
	}
}

// A bad set exits 2 with one file: path: rule per line, like load-data.
func TestRefreshConfig_AnInvalidSetExits2(t *testing.T) {
	freshDatabase(t)
	_, errOut := capture(t)
	t.Setenv("SETTINGS_REPO", "example-org/example-data")
	t.Setenv("SETTINGS_TOKEN", cliToken)
	withFetch(t, func(context.Context, string, string, string) (fs.FS, string, error) {
		return os.DirFS(t.TempDir()), "empty", nil
	})
	if code := run(context.Background(), []string{"refresh-config"}); code != 2 {
		t.Fatalf("exit %d, want 2; stderr %q", code, errOut)
	}
	if !strings.Contains(errOut.String(), "settings/global.yaml") {
		t.Errorf("stderr must name the file, got %q", errOut)
	}
}

// A missing token is a fetch failure too (exit 3), whatever the fetcher would have said.
func TestRefreshConfig_AMissingTokenExits3(t *testing.T) {
	freshDatabase(t)
	_, errOut := capture(t)
	t.Setenv("SETTINGS_REPO", "example-org/example-data")
	t.Setenv("SETTINGS_TOKEN", "")
	t.Setenv("SETTINGS_TOKEN_PARAM", "")
	withFetch(t, func(context.Context, string, string, string) (fs.FS, string, error) {
		t.Error("the fetch ran without a token")
		return nil, "", nil
	})
	if code := run(context.Background(), []string{"refresh-config"}); code != 3 {
		t.Errorf("exit %d, want 3; stderr %q", code, errOut)
	}
}
