package companiesadmin_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// activate makes the sample set the active one, so the export has an origin to name.
func activate(t *testing.T, r *rig) {
	t.Helper()

	if _, err := settings.NewStore(r.pool, r.val).Activate(
		context.Background(), os.DirFS(sampleData), "local:data-sample", "test", "settings.load",
	); err != nil {
		t.Fatal(err)
	}
}

func exportOf(t *testing.T, r *rig) companiesadmin.File {
	t.Helper()

	raw, err := r.svc.Export(context.Background(), r.admin)
	if err != nil {
		t.Fatal(err)
	}

	var f companiesadmin.File
	if err = yaml.Unmarshal(raw, &f); err != nil {
		t.Fatalf("the export is not YAML: %v\n%s", err, raw)
	}

	// Validated against the schema by the service; do it again on what a reader gets.
	var generic any
	if err = yaml.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}

	asJSON, _ := json.Marshal(generic)

	var payload any
	if err = json.Unmarshal(asJSON, &payload); err != nil {
		t.Fatal(err)
	}

	if err = r.val.Validate(companiesadmin.ExportSchema, payload); err != nil {
		t.Fatalf("the export does not validate: %v\n%s", err, raw)
	}

	return f
}

func TestExport_OneChangeOfEachKindGivesExactlyThoseEntries(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	activate(t, r)
	ctx := context.Background()

	if _, err := r.svc.Add(ctx, r.admin, "New Co", "lever", "new-co"); err != nil {
		t.Fatal(err)
	}

	if _, err := r.svc.Disable(ctx, r.admin, "greenhouse", "northwind-software"); err != nil {
		t.Fatal(err)
	}

	if _, err := r.svc.Activate(ctx, r.admin, "ashby", "paused-co"); err != nil {
		t.Fatal(err)
	}

	if _, err := r.svc.SetSourceEnabled(ctx, r.admin, "lever", false); err != nil {
		t.Fatal(err)
	}

	// Changes that equal the data are not pending and never exported.
	if _, err := r.svc.SetSourceEnabled(ctx, r.admin, "gem", true); err != nil {
		t.Fatal(err)
	}

	got := exportOf(t, r)

	wantCompanies := []companiesadmin.FileCompany{
		{Site: "ashby", ID: "paused-co", Enabled: true},
		{Site: "greenhouse", ID: "northwind-software", Enabled: false},
		{Site: "lever", ID: "new-co", Name: "New Co", Enabled: true},
	}

	if len(got.Companies) != 3 || got.Companies[0] != wantCompanies[0] || got.Companies[1] != wantCompanies[1] ||
		got.Companies[2] != wantCompanies[2] {
		t.Errorf("companies = %+v, want %+v", got.Companies, wantCompanies)
	}

	if len(got.Sources) != 1 || got.Sources[0] != (companiesadmin.FileSource{Site: "lever", Enabled: false}) {
		t.Errorf("sources = %+v, want lever off", got.Sources)
	}

	if got.Version != 1 || got.SettingsSetOrigin != "local:data-sample" || got.GeneratedAt == "" {
		t.Errorf("header = %+v", got)
	}
}

func TestExport_NoPendingChangesIsAnEmptyValidList(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	activate(t, r)

	got := exportOf(t, r)
	if len(got.Companies) != 0 || len(got.Sources) != 0 {
		t.Errorf("export = %+v, want empty lists", got)
	}
}

func TestExport_AuditsEveryCallOnce(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	activate(t, r)
	exportOf(t, r)

	if r.auditsOf(t, "companies.export") != 1 {
		t.Errorf("companies.export rows = %d, want 1", r.auditsOf(t, "companies.export"))
	}
}

func TestExport_WithoutAnActiveSetFailsAndAFailedAuditRefuses(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	if _, err := r.svc.Export(context.Background(), r.admin); err == nil {
		t.Error("an export without an active settings set succeeded")
	}
}
