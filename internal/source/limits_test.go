package source

import (
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

const sampleDir = "../../data-sample"

const (
	globalPath     = "settings/global.yaml"
	greenhousePath = "settings/sites/greenhouse.yaml"
	getonbrdPath   = "settings/sites/getonbrd.yaml"
)

type limitsCase struct {
	name    string
	edit    func(t *testing.T, m fstest.MapFS)
	wantErr string
}

// sampleSet loads /data-sample as a settings set after edit changed its files in
// memory. It returns the error from settings.Load too: the schema rules that
// LoadLimits used to apply now live in the settings schemas, and a rejected set
// never reaches LimitsFrom.
func sampleSet(t *testing.T, edit func(m fstest.MapFS)) (*settings.Set, error) {
	t.Helper()
	m := fstest.MapFS{}
	sample := os.DirFS(sampleDir)
	err := fs.WalkDir(sample, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, readErr := fs.ReadFile(sample, p)
		m[p] = &fstest.MapFile{Data: raw}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(m)
	}
	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}
	return settings.Load(m, v)
}

// replace swaps old for new in the file at p, failing the test when old is not there.
func replace(t *testing.T, m fstest.MapFS, p, old, repl string) {
	t.Helper()
	text := string(m[p].Data)
	if !strings.Contains(text, old) {
		t.Fatalf("%s has no %q to replace", p, old)
	}
	m[p] = &fstest.MapFile{Data: []byte(strings.Replace(text, old, repl, 1))}
}

// runLimitsCases asserts for every case that the unmodified sample gives limits
// (the positive control) and the edited one is rejected, naming wantErr, either
// by settings.Load (the schema) or by LimitsFrom (the rules a schema cannot say).
func runLimitsCases(t *testing.T, cases []limitsCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			control, err := sampleSet(t, nil)
			if err != nil {
				t.Fatalf("sample does not load: %v", err)
			}
			if _, limErr := LimitsFrom(control); limErr != nil {
				t.Fatalf("LimitsFrom(sample) = %v, want nil (positive control)", limErr)
			}
			set, err := sampleSet(t, func(m fstest.MapFS) { tc.edit(t, m) })
			if err == nil {
				_, err = LimitsFrom(set)
			}
			if err == nil {
				t.Fatalf("no error for %q, want one naming %q", tc.name, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error %q does not mention %q", err.Error(), tc.wantErr)
			}
		})
	}
}

// The rules the old loader checked with a schema: they must still stop a bad set,
// now in settings.Load.
func TestLimitsFrom_SchemaRules(t *testing.T) {
	runLimitsCases(t, []limitsCase{
		{"misspelled key in run", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, globalPath, "global_concurrency:", "global_concurrencyy:")
		}, "global_concurrency"},
		{"misspelled key in a site", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, greenhousePath, "host:", "hosts:")
		}, "host"},
		{"a board with no attribution", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, getonbrdPath, "attribution: Get on Board", "")
		}, "attribution"},
		{"a host with a scheme and path", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, greenhousePath, "boards-api.greenhouse.io", "https://example.com/x")
		}, "host"},
		{"a key outside the known sites", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, greenhousePath, "key: greenhouse", "key: indeed")
		}, "key"},
		{"max_attempts above 5", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, globalPath, "max_attempts: 3", "max_attempts: 6")
		}, "max_attempts"},
		{"excerpt_max_chars below 200", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, globalPath, "excerpt_max_chars: 1200", "excerpt_max_chars: 100")
		}, "excerpt_max_chars"},
		{"rate.requests below 1", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, greenhousePath, "requests: 10", "requests: 0")
		}, "requests"},
		{"a zero rate.per, which would mean unlimited", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, greenhousePath, "per: 1s", "per: 0s")
		}, "per"},
		{"a zero request_timeout, which would mean no timeout", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, globalPath, "request_timeout: 30s", "request_timeout: 0s")
		}, "request_timeout"},
		{"a zero task_timeout, which would expire every task", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, globalPath, "task_timeout: 2m", "task_timeout: 0ms")
		}, "task_timeout"},
	})
}

func TestLimitsFrom_CrossFieldRules(t *testing.T) {
	runLimitsCases(t, []limitsCase{
		{"per_host_concurrency above global_concurrency", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, globalPath, "per_host_concurrency: 5", "per_host_concurrency: 25")
		}, "per_host_concurrency"},
		{"request_timeout above task_timeout", func(t *testing.T, m fstest.MapFS) {
			replace(t, m, globalPath, "request_timeout: 30s", "request_timeout: 3m")
		}, "request_timeout"},
	})
}

// Every cross-field problem is reported at once, not only the first.
func TestLimitsFrom_ProblemsReportedTogether(t *testing.T) {
	set, err := sampleSet(t, func(m fstest.MapFS) {
		replace(t, m, globalPath, "per_host_concurrency: 5", "per_host_concurrency: 25")
		replace(t, m, globalPath, "request_timeout: 30s", "request_timeout: 3m")
	})
	if err != nil {
		t.Fatalf("settings.Load = %v, want nil: both are rules for LimitsFrom", err)
	}
	_, err = LimitsFrom(set)
	if err == nil {
		t.Fatal("LimitsFrom() = nil, want an error reporting two problems")
	}
	for _, want := range []string{"per_host_concurrency", "request_timeout"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err.Error(), want)
		}
	}
}

func TestLimitsFrom_NilSetIsAnError(t *testing.T) {
	if _, err := LimitsFrom(nil); err == nil {
		t.Fatal("LimitsFrom(nil) = nil error, want one: never an empty Limits mistaken for no limits")
	}
}

func TestLimitsFrom_DisabledSiteReportedAsDisabled(t *testing.T) {
	set, err := sampleSet(t, func(m fstest.MapFS) {
		delete(m, "settings/companies/sample.yaml") // a set may not match a company to a disabled site
		m["settings/sites/ashby.yaml"] = &fstest.MapFile{
			Data: append(m["settings/sites/ashby.yaml"].Data, []byte("enabled: false\n")...),
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	limits, err := LimitsFrom(set)
	if err != nil {
		t.Fatalf("LimitsFrom() = %v, want nil", err)
	}
	got, found := limits.Lookup("ashby")
	if !found {
		t.Fatal(`Lookup("ashby") found = false, want true (disabled, not absent)`)
	}
	if got.Enabled {
		t.Error("ashby.Enabled = true, want false for a site with enabled: false")
	}
	if g, _ := limits.Lookup("greenhouse"); !g.Enabled {
		t.Error("greenhouse.Enabled = false, want true: a site without the attribute is enabled")
	}
}

// Sources lists every site, disabled ones too, in key order, and returns a copy.
func TestLimitsFrom_SourcesSortedByKeyAndCopied(t *testing.T) {
	set, err := sampleSet(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	limits, err := LimitsFrom(set)
	if err != nil {
		t.Fatal(err)
	}
	got := limits.Sources()
	want := []string{
		"ashby", "gem", "getonbrd", "greenhouse", "himalayas", "jobicy", "lever", "remoteok", "teamtailor", "workday",
	}
	if len(got) != len(want) {
		t.Fatalf("Sources() = %d entries, want %d", len(got), len(want))
	}
	for i, key := range want {
		if got[i].Key != key {
			t.Errorf("Sources()[%d].Key = %q, want %q", i, got[i].Key, key)
		}
	}
	got[0].Key = "mutated"
	if limits.Sources()[0].Key != "ashby" {
		t.Error("mutating Sources()'s slice reached the limits")
	}
}

func TestLimitsFrom_LookupUnknownKeyNotFound(t *testing.T) {
	set, err := sampleSet(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	limits, err := LimitsFrom(set)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := limits.Lookup("indeed"); found {
		t.Error(`Lookup("indeed") found = true, want false for an unconfigured key`)
	}
}

// The sample's values by value, never merely "no error".
func TestLimitsFrom_SampleValuesByValue(t *testing.T) {
	set, err := sampleSet(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	limits, err := LimitsFrom(set)
	if err != nil {
		t.Fatalf("LimitsFrom(sample) = %v, want nil", err)
	}
	wantRun := RunLimits{
		GlobalConcurrency:  20,
		PerHostConcurrency: 5,
		RequestTimeout:     30 * time.Second,
		TaskTimeout:        2 * time.Minute,
		MaxAttempts:        3,
		ExcerptMaxChars:    1200,
		UserAgentContact:   "hola@techlatam.dev",
	}
	if limits.Run != wantRun {
		t.Errorf("Run = %+v, want %+v", limits.Run, wantRun)
	}
	got, found := limits.Lookup("getonbrd")
	if !found {
		t.Fatal(`Lookup("getonbrd") found = false, want true`)
	}
	wantGetOnBrd := SourceLimit{
		Key: "getonbrd", Kind: "board", Host: "www.getonbrd.com",
		Rate: Rate{Requests: 20, Per: 5 * time.Second}, Attribution: "Get on Board", Enabled: true,
	}
	if !reflect.DeepEqual(got, wantGetOnBrd) {
		t.Errorf("Lookup(getonbrd) = %+v, want %+v", got, wantGetOnBrd)
	}
}

// A company's own task_timeout reaches the loaded set (ingest gives it to
// that company's task); a company without one keeps zero, the run's.
func TestSampleSet_CompanyTaskTimeout(t *testing.T) {
	set, err := sampleSet(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]time.Duration{}
	for _, c := range set.Companies {
		got[c.Name] = c.TaskTimeout
	}
	if got["Arrayan Systems"] != 10*time.Minute || got["Northwind Software"] != 0 {
		t.Errorf("TaskTimeout = %v, want Arrayan Systems 10m and Northwind Software none", got)
	}
}
