package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const exportHead = "version: 1\ngenerated_at: \"2026-12-18T12:00:00Z\"\nsettings_set_origin: local:data-sample\n"

// checkoutCopy is a temporary copy of the sample data, standing in for a data repo checkout.
func checkoutCopy(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "checkout")
	if err := os.CopyFS(dir, os.DirFS(sampleDir)); err != nil {
		t.Fatal(err)
	}

	return dir
}

// snapshot is every file of dir by path, to compare a folder before and after.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()

	out := map[string]string{}
	root := os.DirFS(dir)

	err := fs.WalkDir(root, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		body, readErr := fs.ReadFile(root, p)
		out[p] = string(body)

		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}

	return out
}

func writeExport(t *testing.T, body string) string {
	t.Helper()

	p := filepath.Join(t.TempDir(), "export.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	return p
}

func exportOf(companies, sources string) string {
	return exportHead + "companies:" + companies + "\nsources:" + sources + "\n"
}

func TestExportData_EveryChangeKindIsAppliedAndCommentsSurvive(t *testing.T) {
	dir := checkoutCopy(t)
	out, errOut := capture(t)

	file := writeExport(t, exportOf(`
  - { site: greenhouse, id: northwind-software, enabled: false }
  - { site: ashby, id: paused-co, enabled: true }
  - { site: lever, id: new-co, name: New Co, enabled: true }
  - { site: gem, id: "12345", name: "Numeric Gem", enabled: true }
  - { site: lever, id: gone-co, enabled: false }`, `
  - { site: lever, enabled: false }`))

	if code := run(context.Background(), []string{"export-data", dir, "--from", file}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	if !strings.Contains(out.String(), "skipped lever/gone-co") {
		t.Errorf("stdout = %q, want the settled disable reported as skipped", out)
	}

	sample := snapshotText(t, dir, "settings/companies/sample.yaml")
	for _, want := range []string{
		"# Invented companies only; never a real company's name or details.",
		"# replaces the layers below it",
		"match: [{site: greenhouse, id: northwind-software}]",
	} {
		if !strings.Contains(sample, want) {
			t.Errorf("sample.yaml lost %q:\n%s", want, sample)
		}
	}

	if !strings.Contains(sample, "enabled: false") || strings.Contains(sample, "enabled: false\n  enabled") {
		t.Errorf("sample.yaml:\n%s", sample)
	}

	added := snapshotText(t, dir, "settings/companies/admin-added.yaml")
	for _, want := range []string{"# Companies added from the admin Companies page", "name: New Co",
		"match: [{site: lever, id: new-co}]", `id: "12345"`} {
		if !strings.Contains(added, want) {
			t.Errorf("admin-added.yaml lacks %q:\n%s", want, added)
		}
	}

	if lever := snapshotText(t, dir, "settings/sites/lever.yaml"); !strings.Contains(lever, "enabled: false") ||
		!strings.Contains(lever, "host: api.lever.co") {
		t.Errorf("lever.yaml:\n%s", lever)
	}

	// The result loads, and says what the export said.
	v, _ := schema.New()

	set, err := settings.Load(os.DirFS(dir), v)
	if err != nil {
		t.Fatalf("the edited checkout does not load: %v", err)
	}

	if c, ok := set.CompanyFor("greenhouse", "northwind-software"); !ok || c.Attrs.Enabled == nil || *c.Attrs.Enabled {
		t.Errorf("northwind = %+v, want disabled", c)
	}

	if c, ok := set.CompanyFor("ashby", "paused-co"); !ok || c.Attrs.Enabled == nil || !*c.Attrs.Enabled {
		t.Errorf("paused-co = %+v, want enabled", c)
	}

	if c, ok := set.CompanyFor("lever", "new-co"); !ok || c.Name != "New Co" {
		t.Errorf("new-co = %+v, want an added company", c)
	}
}

func snapshotText(t *testing.T, dir, rel string) string {
	t.Helper()

	body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))) //nolint:gosec // a test's own temp folder
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

func TestExportData_RefusalsLeaveTheFolderUntouched(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		want string
	}{
		"an enable of a target the checkout does not have": {
			exportOf("\n  - { site: lever, id: nowhere, enabled: true }", " []"), "lever/nowhere",
		},
		"a company that matches several sites": {
			exportOf("\n  - { site: lever, id: examplelabs, enabled: false }", " []"), "lever/examplelabs",
		},
		"a result that does not load": {
			exportOf("\n  - { site: gem, id: has.dot, name: Dotted, enabled: true }", " []"), "nothing written",
		},
		"a site the checkout does not have": {
			exportOf(" []", "\n  - { site: nonesuch, enabled: false }"), "nonesuch",
		},
		"a file that breaks the schema": {
			exportHead + "companies: [{ site: lever, id: x, enabled: yes-please }]\nsources: []\n", "not valid",
		},
		"a file that is not YAML": {"{{{", "export"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := checkoutCopy(t)
			before := snapshot(t, dir)
			_, errOut := capture(t)

			code := run(context.Background(), []string{"export-data", dir, "--from", writeExport(t, tc.body)})
			if code != 1 || !strings.Contains(errOut.String(), tc.want) {
				t.Errorf("exit %d, stderr %q, want exit 1 naming %q", code, errOut, tc.want)
			}

			after := snapshot(t, dir)
			if len(after) != len(before) {
				t.Errorf("files before %d, after %d", len(before), len(after))
			}

			for p, body := range before {
				if after[p] != body {
					t.Errorf("%s changed", p)
				}
			}
		})
	}
}

func TestExportData_UsageAndMissingInputs(t *testing.T) {
	_, _ = capture(t)
	ctx := context.Background()

	for _, args := range [][]string{
		{"export-data"},
		{"export-data", "--from"},
		{"export-data", "a", "b"},
		{"export-data", "a", "--bogus"},
	} {
		if code := run(ctx, args); code != exitUsageError {
			t.Errorf("%v: exit %d, want 64", args, code)
		}
	}

	dir := checkoutCopy(t)

	if code := run(ctx, []string{"export-data", dir, "--from", filepath.Join(t.TempDir(), "missing.yaml")}); code != 1 {
		t.Errorf("a missing file: exit %d, want 1", code)
	}

	if code := run(
		ctx,
		[]string{"export-data", filepath.Join(t.TempDir(), "none"), "--from=" + writeExport(t, exportOf(" []", " []"))},
	); code != 1 {
		t.Errorf("a missing checkout: exit %d, want 1", code)
	}
}

func TestExportData_AnEmptyExportChangesNothing(t *testing.T) {
	dir := checkoutCopy(t)
	before := snapshot(t, dir)
	out, _ := capture(t)

	if code := run(
		context.Background(),
		[]string{"export-data", dir, "--from", writeExport(t, exportOf(" []", " []"))},
	); code != 0 {
		t.Fatalf("exit %d", code)
	}

	if !strings.Contains(out.String(), "nothing to change") {
		t.Errorf("stdout = %q", out)
	}

	for p, body := range snapshot(t, dir) {
		if before[p] != body {
			t.Errorf("%s changed", p)
		}
	}
}

// Without --from the command reads the pending changes from the database.
func TestExportData_ReadsThePendingChangesFromTheDatabase(t *testing.T) {
	pool := freshDatabase(t)
	_, errOut := capture(t)
	ctx := context.Background()

	if code := run(ctx, []string{"load-data", sampleDir}); code != 0 {
		t.Fatalf("load-data: exit %d, stderr %q", code, errOut)
	}

	if _, err := pool.Exec(
		ctx,
		`INSERT INTO source_overrides (source, enabled, updated_by) VALUES ('lever', false, gen_random_uuid())`,
	); err != nil {
		t.Fatal(err)
	}

	dir := checkoutCopy(t)

	if code := run(ctx, []string{"export-data", dir}); code != 0 {
		t.Fatalf("export-data: exit %d, stderr %q", code, errOut)
	}

	if lever := snapshotText(t, dir, "settings/sites/lever.yaml"); !strings.Contains(lever, "enabled: false") {
		t.Errorf("lever.yaml was not switched off:\n%s", lever)
	}
}
