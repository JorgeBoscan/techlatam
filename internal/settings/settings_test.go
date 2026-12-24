package settings_test

import (
	"context"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// abuseKeys are the two ai sub-blocks the abuse controls read; every ai block has them.
const abuseKeys = "  eligibility: {min_account_days: 7, min_active_days: 2}\n" +
	"  new_accounts: {age_days: 30, daily_runs: 20}\n"

// withGlobalExtra is the sample set with extra YAML appended to settings/global.yaml.
func withGlobalExtra(t *testing.T, extra string) fstest.MapFS {
	t.Helper()

	m := baseFS(t)
	sample := os.DirFS(sampleDir)

	err := fs.WalkDir(sample, "settings", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		raw, readErr := fs.ReadFile(sample, p)
		if p == "settings/global.yaml" {
			raw = append(raw, []byte("\n"+extra)...)
		}

		m[p] = &fstest.MapFile{Data: raw}

		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}

	return m
}

// The sample carries the four apply steps in all three languages; the kit reads them in the request's language.
func TestGlobal_ApplyChecklistInTheRequestsLanguage(t *testing.T) {
	g := mustLoad(t, os.DirFS(sampleDir)).Global

	en := g.Checklist("en")
	if len(en) != 4 || en[0] != "Read the official posting" || en[3] != "Mark the job as applied" {
		t.Fatalf("en checklist = %q", en)
	}

	for _, lang := range []string{"es", "pt"} {
		got := g.Checklist(lang)
		if len(got) != 4 || slices.Equal(got, en) {
			t.Errorf("%s checklist = %q, want four translated steps", lang, got)
		}
	}

	if got := g.Checklist("fr"); !slices.Equal(got, en) {
		t.Errorf("an unknown language gave %q, want the English steps", got)
	}
}

// The key is optional: the private data repository stays valid without it.
func TestGlobal_ChecklistAndReportCapAreOptional(t *testing.T) {
	var g settings.Global

	if got := g.Checklist("en"); len(got) != 0 {
		t.Errorf("no checklist gave %q", got)
	}

	if got := g.ReportCap(); got != 20 {
		t.Errorf("default reports per day = %d, want 20", got)
	}

	g.ReportsPerDay = 3
	if got := g.ReportCap(); got != 3 {
		t.Errorf("configured reports per day = %d, want 3", got)
	}
}

func TestGlobal_ChecklistLimitsAreEnforcedByTheSchema(t *testing.T) {
	item := func(s string) string { return "  - {en: \"" + s + "\", es: \"" + s + "\", pt: \"" + s + "\"}\n" }

	tooMany := "apply_checklist:\n" + strings.Repeat(item("step"), 9)
	tooLong := "apply_checklist:\n" + item(strings.Repeat("x", 121))
	noPT := "apply_checklist:\n  - {en: a, es: b}\n"

	for name, extra := range map[string]string{"nine steps": tooMany, "a 121-character step": tooLong, "no pt": noPT} {
		if _, err := load(t, withGlobalExtra(t, extra)); err == nil {
			t.Errorf("%s: the set loaded, want it refused", name)
		}
	}

	if _, err := load(t, withGlobalExtra(t, "reports_per_day: 0\n")); err == nil {
		t.Error("reports_per_day 0 loaded, want it refused")
	}
}

// withAIBlock is the sample set whose ai block (the last block of settings/global.yaml) is replaced by yaml.
func withAIBlock(t *testing.T, yaml string) fstest.MapFS {
	t.Helper()

	m := withGlobalExtra(t, "")
	raw := string(m["settings/global.yaml"].Data)

	i := strings.Index(raw, "\nai:")
	if i < 0 {
		t.Fatal("the sample has no ai block")
	}

	m["settings/global.yaml"].Data = []byte(raw[:i] + "\n" + yaml)

	return m
}

func TestAI_SampleHasTheFourCandidatesAndTheActiveOneIsLuna(t *testing.T) {
	ai := mustLoad(t, os.DirFS(sampleDir)).Global.AI

	if len(ai.Models) != 4 {
		t.Fatalf("%d models in the sample, want the four candidates", len(ai.Models))
	}

	m, ok := ai.ActiveModel()
	if !ok || m.ID != "openai/gpt-6-luna" || m.Maker != "OpenAI" || len(m.Hosts) != 2 ||
		m.Hosts[0].Slug != "openai" || m.Hosts[0].Name != "OpenAI" || m.Hosts[1].Slug != "azure" ||
		m.Hosts[1].Name != "Microsoft Azure" || m.ConsentTextVersion != "2026-12-ai-2" {
		t.Fatalf("active model = %+v, %v", m, ok)
	}

	if m.RetentionCopy != "zdr" {
		t.Errorf("retention copy = %q, want the zdr default", m.RetentionCopy)
	}
}

func TestAI_AbsentBlockMeansNoModel(t *testing.T) {
	m := withAIBlock(t, "")
	if _, ok := mustLoad(t, m).Global.AI.ActiveModel(); ok {
		t.Error("a set with no ai block has an active model")
	}
}

func TestAI_TheLoadRefusesWhatBreaksTheRules(t *testing.T) {
	entry := func(id, in, out, hosts string) string {
		return "    - id: " + id + "\n      maker: M\n      display: D\n      hosts: " + hosts +
			"\n      price_per_m: {input: " + in + ", output: " + out + "}\n      consent_text_version: v1\n"
	}
	ok := "[{slug: a, name: A}]"
	head := "ai:\n  price_ceiling_per_m: {input: 0.10, output: 0.50}\n" + abuseKeys

	cases := []struct{ name, yaml, wantPath string }{
		{"a model that is not in models", head + "  model: x/missing\n  models:\n" + entry("x/y", "0.1", "0.5", ok),
			"ai.model"},
		{"an input price above the ceiling", head + "  model: x/y\n  models:\n" + entry("x/y", "0.11", "0.5", ok),
			"ai.models[0].price_per_m"},
		{"an output price above the ceiling", head + "  model: x/y\n  models:\n" + entry("x/y", "0.1", "0.51", ok),
			"ai.models[0].price_per_m"},
		{
			"one entry above the ceiling among good ones",
			head + "  model: x/y\n  models:\n" + entry("x/y", "0.1", "0.5", ok) +
				entry("x/z", "1", "5", ok),
			"ai.models[1].price_per_m",
		},
		{"an entry with no hosts", head + "  model: x/y\n  models:\n" + entry("x/y", "0.1", "0.5", "[]"), "hosts"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := load(t, withAIBlock(t, tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.wantPath) {
				t.Fatalf("load() = %v, want a problem at %q", err, tc.wantPath)
			}
		})
	}

	good := head + "  model: x/y\n  models:\n" + entry("x/y", "0.1", "0.5", ok)
	if _, err := load(t, withAIBlock(t, good)); err != nil {
		t.Fatalf("a valid ai block was refused: %v", err)
	}
}

// F22: tailoring_consent_text_version is optional; absent loads (tailoring is then unavailable), present is read, and
// an empty or over-long one is refused.
func TestAI_TailoringConsentTextVersion(t *testing.T) {
	head := "ai:\n  price_ceiling_per_m: {input: 0.10, output: 0.50}\n" + abuseKeys + "  model: x/y\n  models:\n"
	entry := func(extra string) string {
		return head + "    - {id: x/y, maker: M, display: D, hosts: [{slug: a, name: A}], " +
			"price_per_m: {input: 0.1, output: 0.5}, consent_text_version: v1" + extra + "}\n"
	}

	absent := mustLoad(t, withAIBlock(t, entry("")))
	if m, _ := absent.Global.AI.ActiveModel(); m.TailoringConsentTextVersion != "" {
		t.Errorf("absent field read as %q", m.TailoringConsentTextVersion)
	}

	set := mustLoad(t, withAIBlock(t, entry(", tailoring_consent_text_version: t1")))
	if m, _ := set.Global.AI.ActiveModel(); m.TailoringConsentTextVersion != "t1" {
		t.Errorf("tailoring text version = %q, want t1", m.TailoringConsentTextVersion)
	}

	for name, extra := range map[string]string{
		"empty":    ", tailoring_consent_text_version: \"\"",
		"too long": ", tailoring_consent_text_version: " + strings.Repeat("x", 51),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := load(t, withAIBlock(t, entry(extra))); err == nil {
				t.Fatal("an invalid tailoring_consent_text_version loaded, want it refused")
			}
		})
	}
}

// The sample's active model carries the tailoring text version, so local runs can switch tailoring on.
func TestAI_SampleActiveModelHasATailoringTextVersion(t *testing.T) {
	m, _ := mustLoad(t, os.DirFS(sampleDir)).Global.AI.ActiveModel()
	if m.TailoringConsentTextVersion == "" {
		t.Error("the sample's active model has no tailoring_consent_text_version")
	}
}

// The start values come from the sample file, never from code (C-006).
func TestAbuseControls_SampleCarriesTheStartValues(t *testing.T) {
	g := mustLoad(t, os.DirFS(sampleDir)).Global

	if g.AI.Eligibility == nil || *g.AI.Eligibility != (settings.AIEligibility{MinAccountDays: 7, MinActiveDays: 2}) {
		t.Errorf("eligibility = %+v, want 7 days and 2 active days", g.AI.Eligibility)
	}

	if g.AI.NewAccounts == nil || *g.AI.NewAccounts != (settings.AINewAccounts{AgeDays: 30, DailyRuns: 20}) {
		t.Errorf("new_accounts = %+v, want 30 days and 20 runs", g.AI.NewAccounts)
	}

	if g.Admin.SignupBurstPerDay != 25 {
		t.Errorf("signup_burst_per_day = %d, want 25", g.Admin.SignupBurstPerDay)
	}
}

func TestAbuseControls_TheLoadRefusesWhatIsMissingOrOutOfRange(t *testing.T) {
	head := "ai:\n  price_ceiling_per_m: {input: 0.10, output: 0.50}\n  model: x/y\n"
	models := "  models:\n    - {id: x/y, maker: M, display: D, hosts: [{slug: a, name: A}], " +
		"price_per_m: {input: 0.1, output: 0.5}, consent_text_version: v1}\n"
	elig := "  eligibility: {min_account_days: 7, min_active_days: 2}\n"
	caps := "  new_accounts: {age_days: 30, daily_runs: 20}\n"

	cases := map[string]string{
		"a negative account age":  head + "  eligibility: {min_account_days: -1, min_active_days: 2}\n" + caps + models,
		"a negative active days":  head + "  eligibility: {min_account_days: 7, min_active_days: -1}\n" + caps + models,
		"a negative new-acct age": head + elig + "  new_accounts: {age_days: -1, daily_runs: 20}\n" + models,
		"zero daily runs":         head + elig + "  new_accounts: {age_days: 30, daily_runs: 0}\n" + models,
	}

	for name, yaml := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := load(t, withAIBlock(t, yaml)); err == nil {
				t.Fatal("the set loaded, want it refused")
			}
		})
	}

	if _, err := load(t, withAIBlock(t, head+elig+caps+models)); err != nil {
		t.Fatalf("a valid block was refused: %v", err)
	}

	if _, err := load(t, withGlobalExtra(t, "admin: {signup_burst_per_day: -1}\n")); err == nil {
		t.Error("a negative signup_burst_per_day loaded, want it refused")
	}
}

// A set stored by 1.1.0 has an ai block without the abuse-control keys. It must load, activate and decode again, with
// both keys absent (nil, not zero values), so the guard can fail closed on them.
func TestAbuseControls_AnEarlierReleasesAIBlockLoadsWithTheKeysAbsent(t *testing.T) {
	old := "ai:\n  price_ceiling_per_m: {input: 0.10, output: 0.50}\n  model: x/y\n" +
		"  models:\n    - {id: x/y, maker: M, display: D, hosts: [{slug: a, name: A}], " +
		"price_per_m: {input: 0.1, output: 0.5}, consent_text_version: v1}\n"
	files := withAIBlock(t, old)

	set := mustLoad(t, files)
	if set.Global.AI.Eligibility != nil || set.Global.AI.NewAccounts != nil {
		t.Fatalf(
			"Load: eligibility %v, new_accounts %v; want both absent",
			set.Global.AI.Eligibility,
			set.Global.AI.NewAccounts,
		)
	}

	st, _ := storeFor(t)
	ctx := context.Background()

	if _, err := st.Activate(ctx, files, "local:test", "cli:test", "settings.load"); err != nil {
		t.Fatalf("Activate: %v", err)
	}

	active, _, err := st.Active(ctx)
	if err != nil {
		t.Fatalf("Active: %v", err)
	}

	if _, ok := active.Global.AI.ActiveModel(); !ok || active.Global.AI.Eligibility != nil ||
		active.Global.AI.NewAccounts != nil {
		t.Errorf("Active: ai = %+v; want the model and both keys absent", active.Global.AI)
	}
}

// ai.rank_reasoning_effort is optional (absent loads as empty, which sends no parameter) and only takes a value the
// provider accepts (v1-12).
func TestAI_RankReasoningEffortIsOptionalAndRefusesUnknownValues(t *testing.T) {
	block := func(extra string) string {
		return "ai:\n  price_ceiling_per_m: {input: 0.10, output: 0.50}\n" + abuseKeys + extra +
			"  model: x/y\n  models:\n    - {id: x/y, maker: M, display: D, hosts: [{slug: a, name: A}], " +
			"price_per_m: {input: 0.1, output: 0.5}, consent_text_version: v1}\n"
	}

	for _, tc := range []struct{ name, extra, want string }{
		{"set to none", "  rank_reasoning_effort: none\n", "none"},
		{"set to high", "  rank_reasoning_effort: high\n", "high"},
		{"absent", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustLoad(t, withAIBlock(t, block(tc.extra))).Global.AI.RankReasoningEffort; got != tc.want {
				t.Errorf("RankReasoningEffort = %q, want %q", got, tc.want)
			}
		})
	}

	if _, err := load(t, withAIBlock(t, block("  rank_reasoning_effort: turbo\n"))); err == nil {
		t.Error("an unknown rank_reasoning_effort loaded, want the schema to refuse it")
	}
}

// withCooldown is the sample set with the source re-run cooldown line changed to value.
func withCooldown(t *testing.T, value string) fstest.MapFS {
	t.Helper()

	return withSampleLine(t, "source_rerun_cooldown_hours: 6", "source_rerun_cooldown_hours: "+value)
}

// withSampleLine is the sample set with one line of its global.yaml replaced.
func withSampleLine(t *testing.T, line, to string) fstest.MapFS {
	t.Helper()

	m := baseFS(t)
	sample := os.DirFS(sampleDir)

	err := fs.WalkDir(sample, "settings", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		raw, readErr := fs.ReadFile(sample, p)
		if p == "settings/global.yaml" {
			if !strings.Contains(string(raw), line) {
				t.Fatal("the sample global.yaml has no " + line + " line")
			}

			raw = []byte(strings.Replace(string(raw), line, to, 1))
		}

		m[p] = &fstest.MapFile{Data: raw}

		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}

	return m
}

// The server-error threshold comes from the sample (2), 0 or an absent block means no warning, and the schema refuses
// a negative value or one over 100.
func TestAdmin_ServerErrorRatePercent(t *testing.T) {
	const line = "server_error_rate_percent: 2"

	sample := mustLoad(t, os.DirFS(sampleDir)).Global.Admin
	if sample.ServerErrorRatePercent != 2 {
		t.Errorf("sample server_error_rate_percent = %v, want 2", sample.ServerErrorRatePercent)
	}

	if got := (settings.Admin{}).ServerErrorRatePercent; got != 0 {
		t.Errorf("absent server_error_rate_percent = %v, want 0 (no warning)", got)
	}

	zero := mustLoad(t, withSampleLine(t, line, "server_error_rate_percent: 0")).Global.Admin
	if zero.ServerErrorRatePercent != 0 {
		t.Errorf("server_error_rate_percent 0 = %v, want 0", zero.ServerErrorRatePercent)
	}

	for _, bad := range []string{"-0.5", "100.5"} {
		if _, err := load(t, withSampleLine(t, line, "server_error_rate_percent: "+bad)); err == nil {
			t.Errorf("server_error_rate_percent %s loaded, want it refused by the schema", bad)
		}
	}
}

// The cooldown comes from the sample (6), 0 means no wait, a missing block or key is 6 h (the restrictive direction),
// and the schema refuses more than a week.
func TestAdmin_SourceRerunCooldown(t *testing.T) {
	if got := mustLoad(t, os.DirFS(sampleDir)).Global.Admin.SourceRerunCooldown(); got != 6*time.Hour {
		t.Errorf("sample cooldown = %v, want 6h", got)
	}

	if got := (settings.Admin{}).SourceRerunCooldown(); got != 6*time.Hour {
		t.Errorf("absent cooldown = %v, want the 6h fallback", got)
	}

	if got := mustLoad(t, withCooldown(t, "0")).Global.Admin.SourceRerunCooldown(); got != 0 {
		t.Errorf("cooldown 0 = %v, want no wait", got)
	}

	if _, err := load(t, withCooldown(t, "169")); err == nil {
		t.Error("a cooldown of 169 hours loaded, want it refused by the schema")
	}

	if _, err := load(t, withCooldown(t, "-1")); err == nil {
		t.Error("a negative cooldown loaded, want it refused by the schema")
	}
}

// The two usage keys (F15): the sample sets both, a set with neither gets the default group of 5 and only the admins
// excluded, the lists are merged without duplicates, and the schema refuses a group of 0 or an entry that is no email.
func TestUsageSettings(t *testing.T) {
	sample := mustLoad(t, os.DirFS(sampleDir))
	if got := sample.ExcludedEmails(); !slices.Equal(
		got,
		[]string{"dev-admin@example.test", "test-account@example.test"},
	) {
		t.Errorf("sample ExcludedEmails = %v, want the admin then the test account", got)
	}

	bare := layering(t)
	if got := bare.ExcludedEmails(); !slices.Equal(got, []string{"dev-admin@example.test"}) || bare.MinGroup() != 5 {
		t.Errorf("absent keys: ExcludedEmails = %v, MinGroup = %d, want the admin only and 5", got, bare.MinGroup())
	}

	m := edit(t, globalRel, "admin_emails: [dev-admin@example.test]\n",
		"admin_emails: [dev-admin@example.test]\nmetrics_excluded_emails: [qa@example.test, dev-admin@example.test]\n"+
			"metrics_min_group: 3\n")

	set := mustLoad(t, m)
	if got := set.ExcludedEmails(); !slices.Equal(got, []string{"dev-admin@example.test", "qa@example.test"}) {
		t.Errorf("merged ExcludedEmails = %v, want the admin once and the test account", got)
	}

	if set.MinGroup() != 3 {
		t.Errorf("MinGroup = %d, want 3", set.MinGroup())
	}

	for name, line := range map[string]string{
		"group 0":      "metrics_min_group: 0\n",
		"group 51":     "metrics_min_group: 51\n",
		"not an email": "metrics_excluded_emails: [not-an-email]\n",
	} {
		bad := edit(
			t,
			globalRel,
			"admin_emails: [dev-admin@example.test]\n",
			"admin_emails: [dev-admin@example.test]\n"+line,
		)
		if _, err := load(t, bad); err == nil {
			t.Errorf("%s: loaded, want it refused by the schema", name)
		}
	}
}

// The two CV statistics keys (F15): the sample sets both, a set with neither has no text version and a group of 20, a
// file may raise the group but the schema refuses a value below 20, and the accessor floors at 20 even for a Set built
// by hand.
func TestCVStatisticsSettings(t *testing.T) {
	sample := mustLoad(t, os.DirFS(sampleDir))
	if sample.CVStatisticsConsentTextVersion() != "2026-12-stats-1" || sample.CVStatisticsMinGroup() != 20 {
		t.Errorf("sample = %q, %d, want 2026-12-stats-1 and 20",
			sample.CVStatisticsConsentTextVersion(), sample.CVStatisticsMinGroup())
	}

	bare := layering(t)
	if bare.CVStatisticsConsentTextVersion() != "" || bare.CVStatisticsMinGroup() != 20 {
		t.Errorf(
			"absent keys = %q, %d, want none and 20",
			bare.CVStatisticsConsentTextVersion(),
			bare.CVStatisticsMinGroup(),
		)
	}

	const anchor = "admin_emails: [dev-admin@example.test]\n"

	set := mustLoad(t, edit(t, globalRel, anchor, anchor+"cv_statistics_min_group: 25\n"))
	if set.CVStatisticsMinGroup() != 25 {
		t.Errorf("CVStatisticsMinGroup = %d, want 25", set.CVStatisticsMinGroup())
	}

	for _, line := range []string{"cv_statistics_min_group: 19\n", "cv_statistics_consent_text_version: \"\"\n"} {
		if _, err := load(t, edit(t, globalRel, anchor, anchor+line)); err == nil {
			t.Errorf("%q loaded, want the schema to refuse it", line)
		}
	}

	byHand := &settings.Set{Global: settings.Global{CVStatisticsMinGroup: 5}}
	if got := byHand.CVStatisticsMinGroup(); got != 20 {
		t.Errorf("a hand-built group of 5 gives %d, want the floor of 20", got)
	}
}

// cv_statistics_max_person_share: absent or 0 is 50, a tighter value is kept, a looser one is clamped to 50, and the
// schema refuses a value outside 1..100. The sample sets 50.
func TestCVStatisticsMaxPersonShare(t *testing.T) {
	if got := mustLoad(t, os.DirFS(sampleDir)).CVStatisticsMaxPersonShare(); got != 50 {
		t.Errorf("the sample gives %d, want 50", got)
	}

	for _, c := range []struct{ in, want int }{{0, 50}, {30, 30}, {50, 50}, {80, 50}, {100, 50}, {-5, 1}} {
		set := &settings.Set{Global: settings.Global{CVStatisticsMaxPersonShare: c.in}}
		if got := set.CVStatisticsMaxPersonShare(); got != c.want {
			t.Errorf("share %d gives %d, want %d (a file can tighten the share, never loosen it)", c.in, got, c.want)
		}
	}

	const anchor = "admin_emails: [dev-admin@example.test]\n"

	if set := mustLoad(
		t,
		edit(t, globalRel, anchor, anchor+"cv_statistics_max_person_share: 30\n"),
	); set.CVStatisticsMaxPersonShare() != 30 {
		t.Errorf("a file with 30 gives %d, want 30", set.CVStatisticsMaxPersonShare())
	}

	for _, line := range []string{"cv_statistics_max_person_share: 0\n", "cv_statistics_max_person_share: 101\n"} {
		if _, err := load(t, edit(t, globalRel, anchor, anchor+line)); err == nil {
			t.Errorf("%q loaded, want the schema to refuse it", line)
		}
	}
}

// ai.onboarding_cv_reads_per_day is optional: absent means 3; the sample sets it; a value under 1 is refused.
func TestOnboardingCVReadsPerDay_DefaultSampleAndRange(t *testing.T) {
	if got := (settings.AI{}).OnboardingCVReads(); got != 3 {
		t.Errorf("absent: %d reads a day, want the default 3", got)
	}

	if got := mustLoad(t, os.DirFS(sampleDir)).Global.AI.OnboardingCVReads(); got != 3 {
		t.Errorf("the sample: %d reads a day, want 3", got)
	}

	head := "ai:\n  price_ceiling_per_m: {input: 0.10, output: 0.50}\n  model: x/y\n"
	models := "  models:\n    - {id: x/y, maker: M, display: D, hosts: [{slug: a, name: A}], " +
		"price_per_m: {input: 0.1, output: 0.5}, consent_text_version: v1}\n"

	if _, err := load(t, withAIBlock(t, head+"  onboarding_cv_reads_per_day: 0\n"+models)); err == nil {
		t.Error("0 reads a day loaded, want it refused")
	}

	set := mustLoad(t, withAIBlock(t, head+"  onboarding_cv_reads_per_day: 5\n"+models))
	if got := set.Global.AI.OnboardingCVReads(); got != 5 {
		t.Errorf("set to 5: got %d", got)
	}
}
