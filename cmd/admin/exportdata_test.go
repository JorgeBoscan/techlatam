package main

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const exportHead = "version: 1\ngenerated_at: \"2026-12-18T12:00:00Z\"\nsettings_set_origin: local:data-sample\n"

const layoutCompanies = `# Invented companies only.

-   name: Northwind Software   # the first one
    match: [{ site: greenhouse, id: northwind-software }]
    note: Sample company.

-   name: Paused Co
    match: [{ site: ashby, id: paused-co }]
    enabled: false # off for now

# between entries
-   name: Quetzal Labs
    match: [{ site: lever, id: quetzal-labs }]
    # a comment that follows the entry

-   name: Cedro Data
    match: [{ site: greenhouse, id: cedro-data }]
    exclude_title_keywords: [sales]
`

const layoutLever = `key: lever
kind: ats

# the host
host: api.lever.co   # fixed
rate: { requests: 10, per: 1s }
allowed_work_modes: [remote]
exclude_title_keywords: [intern]

# end
`

const layoutAdded = `# Companies added from the admin Companies page.

-   name: Old Co
    match: [{ site: lever, id: old-co }]

# end note
`

const (
	layoutPath = "settings/companies/sample.yaml"
	leverPath  = "settings/sites/lever.yaml"
	addedPath  = "settings/companies/admin-added.yaml"
)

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
		"match: [{ site: greenhouse, id: northwind-software }]",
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

// The layout tests: a checkout written the way a person lays it out, and an export whose diff must be only its change.

// layoutCheckout is a checkout whose files use the layout above, plus the files given (path to body).
func layoutCheckout(t *testing.T, extra map[string]string) string {
	t.Helper()

	dir := checkoutCopy(t)
	files := map[string]string{layoutPath: layoutCompanies, leverPath: layoutLever}

	for p, body := range extra {
		files[p] = body
	}

	for p, body := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// exportInto runs the command on dir with the companies and sources given (inline flow maps) and returns the exit
// code and stderr.
func exportInto(t *testing.T, dir, companies, sources string) (int, string) {
	t.Helper()

	_, errOut := capture(t)
	code := run(
		context.Background(),
		[]string{"export-data", dir, "--from", writeExport(t, exportOf(companies, sources))},
	)

	return code, errOut.String()
}

// wantReplaced asserts after is before with the one line at idx (0-based) replaced by want.
func wantReplaced(t *testing.T, before, after string, idx int, want string) {
	t.Helper()

	b, a := strings.Split(before, "\n"), strings.Split(after, "\n")
	if len(a) != len(b) {
		t.Fatalf("line count %d, want %d:\n%s", len(a), len(b), after)
	}

	got := slices.Clone(a)
	got[idx] = b[idx]

	if !slices.Equal(got, b) || a[idx] != want {
		t.Errorf("want only line %d changed to %q:\n%s", idx+1, want, after)
	}
}

// wantInserted asserts after is before with the lines in want inserted at idx (0-based).
func wantInserted(t *testing.T, before, after string, idx int, want ...string) {
	t.Helper()

	a := strings.Split(after, "\n")
	if idx+len(want) > len(a) || !slices.Equal(a[idx:idx+len(want)], want) ||
		strings.Join(slices.Delete(slices.Clone(a), idx, idx+len(want)), "\n") != before {
		t.Errorf("want %q inserted at line %d and nothing else changed:\n%s", want, idx+1, after)
	}
}

func TestExportData_FlippingEnabledChangesOnlyTheValueToken(t *testing.T) {
	dir := layoutCheckout(t, nil)

	if code, errOut := exportInto(t, dir, "\n  - { site: ashby, id: paused-co, enabled: true }", " []"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	wantReplaced(t, layoutCompanies, snapshotText(t, dir, layoutPath), 8, "    enabled: true # off for now")
}

func TestExportData_AMissingEnabledIsAddedAfterTheEntryAtItsKeyColumn(t *testing.T) {
	dir := layoutCheckout(t, nil)

	if code, errOut := exportInto(t, dir, "\n  - { site: lever, id: quetzal-labs, enabled: false }", " []"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	wantInserted(t, layoutCompanies, snapshotText(t, dir, layoutPath), 13, "    enabled: false")
}

func TestExportData_SeveralChangesToOneFileKeepEveryOtherByte(t *testing.T) {
	dir := layoutCheckout(t, nil)

	code, errOut := exportInto(t, dir, `
  - { site: lever, id: quetzal-labs, enabled: false }
  - { site: ashby, id: paused-co, enabled: true }
  - { site: greenhouse, id: cedro-data, enabled: false }
  - { site: greenhouse, id: northwind-software, enabled: false }`, " []")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	want := strings.NewReplacer(
		"    note: Sample company.\n", "    note: Sample company.\n    enabled: false\n",
		"enabled: false # off for now", "enabled: true # off for now",
		"    # a comment that follows", "    enabled: false\n    # a comment that follows",
		"[sales]\n", "[sales]\n    enabled: false\n",
	).Replace(layoutCompanies)

	if got := snapshotText(t, dir, layoutPath); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestExportData_AMissingEnabledOfASiteFileIsAddedAfterItsLastKey(t *testing.T) {
	dir := layoutCheckout(t, nil)

	if code, errOut := exportInto(t, dir, " []", "\n  - { site: lever, enabled: false }"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	wantInserted(t, layoutLever, snapshotText(t, dir, leverPath), 8, "enabled: false")
}

func TestExportData_AnAddedCompanyIsAppendedAtTheFilesItemIndentation(t *testing.T) {
	dir := layoutCheckout(t, map[string]string{addedPath: layoutAdded})

	code, errOut := exportInto(t, dir, `
  - { site: lever, id: new-co, name: New Co, enabled: true }
  - { site: ashby, id: newer-co, name: Newer Co, enabled: true }`, " []")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	wantInserted(t, layoutAdded, snapshotText(t, dir, addedPath), 4,
		"-   name: New Co",
		"    match: [{ site: lever, id: new-co }]",
		"-   name: Newer Co",
		"    match: [{ site: ashby, id: newer-co }]",
	)

	v, _ := schema.New()
	if _, err := settings.Load(os.DirFS(dir), v); err != nil {
		t.Fatalf("the edited checkout does not load: %v", err)
	}
}

func TestExportData_AFreshAddedFileIsCreatedWithItsHeader(t *testing.T) {
	dir := layoutCheckout(t, nil)

	if code, errOut := exportInto(
		t,
		dir,
		"\n  - { site: lever, id: new-co, name: New Co, enabled: true }",
		" []",
	); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	added := snapshotText(t, dir, addedPath)
	if !strings.HasPrefix(added, "# Companies added from the admin Companies page") ||
		!strings.Contains(added, "- name: New Co\n  match: [{site: lever, id: new-co}]\n") {
		t.Errorf("admin-added.yaml:\n%s", added)
	}

	v, _ := schema.New()
	if _, err := settings.Load(os.DirFS(dir), v); err != nil {
		t.Fatalf("the edited checkout does not load: %v", err)
	}
}

func TestExportData_AFileWithoutATrailingNewlineEndsAsItDid(t *testing.T) {
	noNewline := strings.TrimSuffix(layoutCompanies, "\n")
	dir := layoutCheckout(t, map[string]string{layoutPath: noNewline})

	if code, errOut := exportInto(
		t,
		dir,
		"\n  - { site: greenhouse, id: cedro-data, enabled: false }",
		" []",
	); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	got := snapshotText(t, dir, layoutPath)
	if want := noNewline + "\n    enabled: false"; got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
}

func TestExportData_RefusesWhatItCannotEditInPlace(t *testing.T) {
	for name, tc := range map[string]struct {
		file, body, want string
	}{
		"a file with CRLF line endings": {
			layoutPath, strings.ReplaceAll(layoutCompanies, "\n", "\r\n"), "CRLF",
		},
		"a flow-style entry that needs a new key": {
			layoutPath, "- { name: Flowy, match: [{ site: lever, id: quetzal-labs }] }\n", "Flowy",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := layoutCheckout(t, map[string]string{tc.file: tc.body})
			before := snapshot(t, dir)

			code, errOut := exportInto(t, dir, "\n  - { site: lever, id: quetzal-labs, enabled: false }", " []")
			if code != 1 || !strings.Contains(errOut, tc.want) || !strings.Contains(errOut, tc.file) {
				t.Errorf("exit %d, stderr %q, want exit 1 naming %q and %s", code, errOut, tc.want, tc.file)
			}

			if !maps.Equal(snapshot(t, dir), before) {
				t.Error("the folder changed")
			}
		})
	}
}

// An entry's own key and an item appended at the same line: the key stays with its entry, whatever the export order.
func TestExportData_AnEntrysKeyLandsBeforeAnItemAppendedAfterIt(t *testing.T) {
	add := "{ site: lever, id: new-co, name: New Co, enabled: true }"
	off := "{ site: lever, id: old-co, enabled: false }"

	for name, companies := range map[string]string{
		"the add first":     "\n  - " + add + "\n  - " + off,
		"the disable first": "\n  - " + off + "\n  - " + add,
	} {
		t.Run(name, func(t *testing.T) {
			dir := layoutCheckout(t, map[string]string{addedPath: layoutAdded})

			if code, errOut := exportInto(t, dir, companies, " []"); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}

			wantInserted(t, layoutAdded, snapshotText(t, dir, addedPath), 4,
				"    enabled: false",
				"-   name: New Co",
				"    match: [{ site: lever, id: new-co }]",
			)
		})
	}
}

// The end of an entry is where its last value ends, not where it starts: a block scalar, a multi-line plain scalar or
// a multi-line flow list at the end of a company entry, a site file or the added file's last item is passed.
func TestExportData_AKeyIsAddedAfterTheEndOfAMultiLineLastValue(t *testing.T) {
	tails := map[string]string{
		"a literal block":         "    note: |\n        first\n        second\n",
		"a folded block":          "    note: >\n        folded\n\n        more\n",
		"a multi-line flow":       "    exclude_title_keywords: [sales,\n        marketing]\n",
		"a multi-line plain":      "    note: a plain scalar that\n        continues here\n",
		"a flow closed on a line": "    exclude_title_keywords: [\n        sales,\n    ]\n",
	}
	next := "\n# before the next\n-   name: Cedro Data\n    match: [{ site: greenhouse, id: cedro-data }]\n"

	for name, tail := range tails {
		for pos, after := range map[string]string{"last in the file": "", "before another entry": next} {
			t.Run(name+", "+pos, func(t *testing.T) {
				head := "-   name: Quetzal Labs\n    match: [{ site: lever, id: quetzal-labs }]\n"
				body := "# top\n\n" + head + tail + after
				dir := layoutCheckout(t, map[string]string{layoutPath: body})

				if code, errOut := exportInto(
					t,
					dir,
					"\n  - { site: lever, id: quetzal-labs, enabled: false }",
					" []",
				); code != 0 {
					t.Fatalf("exit %d, stderr %q", code, errOut)
				}

				want := "# top\n\n" + head + tail + "    enabled: false\n" + after
				if got := snapshotText(t, dir, layoutPath); got != want {
					t.Errorf("got:\n%s\nwant:\n%s", got, want)
				}
			})
		}
	}
}

func TestExportData_AKeyIsAddedAfterAFoldedNoteEndingASiteFile(t *testing.T) {
	site := layoutLever + "note: >\n  a note that\n  runs on\n\n# end of the file\n"
	dir := layoutCheckout(t, map[string]string{leverPath: site})

	if code, errOut := exportInto(t, dir, " []", "\n  - { site: lever, enabled: false }"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	want := strings.Replace(site, "  runs on\n", "  runs on\nenabled: false\n", 1)
	if got := snapshotText(t, dir, leverPath); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestExportData_AnItemIsAppendedAfterTheEndOfTheLastItemsMultiLineValue(t *testing.T) {
	for name, tail := range map[string]string{
		"a literal block":   "    note: |\n        two\n        lines\n",
		"a multi-line flow": "    exclude_title_keywords: [sales,\n        marketing]\n",
	} {
		t.Run(name, func(t *testing.T) {
			head := "# header\n\n-   name: Old Co\n    match: [{ site: lever, id: old-co }]\n"
			added := head + tail + "\n# end note\n"
			dir := layoutCheckout(t, map[string]string{addedPath: added})

			if code, errOut := exportInto(
				t,
				dir,
				"\n  - { site: ashby, id: new-co, name: New Co, enabled: true }",
				" []",
			); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}

			want := strings.Replace(added, tail, tail+"-   name: New Co\n    match: [{ site: ashby, id: new-co }]\n", 1)
			if got := snapshotText(t, dir, addedPath); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// The appended match follows the file's flow-map spacing: with the braces written unspaced, it stays unspaced.
func TestExportData_AnAppendedMatchKeepsAnUnspacedFilesFlowMapSpacing(t *testing.T) {
	added := "-   name: Old Co\n    match: [{site: lever, id: old-co}]\n"
	dir := layoutCheckout(t, map[string]string{addedPath: added})

	if code, errOut := exportInto(
		t, dir, "\n  - { site: ashby, id: new-co, name: New Co, enabled: true }", " []",
	); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}

	want := added + "-   name: New Co\n    match: [{site: ashby, id: new-co}]\n"
	if got := snapshotText(t, dir, addedPath); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// A literal block whose last line starts with # reads as content, so a key placed before it would change the note:
// the edited file no longer parses to what the change describes, and nothing is written.
func TestExportData_ARefusalNamesTheFileAndTheEntryAndWritesNothing(t *testing.T) {
	body := "-   name: Hashy Co\n    match: [{ site: lever, id: hashy-co }]\n" +
		"    note: |\n        text\n        # kept\n"
	dir := layoutCheckout(t, map[string]string{layoutPath: body})
	before := snapshot(t, dir)

	code, errOut := exportInto(t, dir, "\n  - { site: lever, id: hashy-co, enabled: false }", " []")
	if code != 1 || !strings.Contains(errOut, layoutPath) || !strings.Contains(errOut, `"Hashy Co"`) {
		t.Errorf("exit %d, stderr %q, want exit 1 naming %s and the entry", code, errOut, layoutPath)
	}

	if !maps.Equal(snapshot(t, dir), before) {
		t.Error("the folder changed")
	}
}

func TestExportData_AnEmptyEnabledIsRefusedWithTheEntrysName(t *testing.T) {
	body := "-   name: Nully Co\n    match: [{ site: lever, id: nully-co }]\n    enabled:\n"
	dir := layoutCheckout(t, map[string]string{layoutPath: body})
	before := snapshot(t, dir)

	code, errOut := exportInto(t, dir, "\n  - { site: lever, id: nully-co, enabled: false }", " []")
	if code != 1 || !strings.Contains(errOut, `"Nully Co"`) || !strings.Contains(errOut, "enabled") {
		t.Errorf("exit %d, stderr %q, want exit 1 naming the entry", code, errOut)
	}

	if !maps.Equal(snapshot(t, dir), before) {
		t.Error("the folder changed")
	}
}
