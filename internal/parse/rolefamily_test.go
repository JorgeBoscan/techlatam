package parse_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

// familyKeys are invented taxonomy keys; the rules below are invented too, so these tests do not depend on the
// wording of data-sample.
const familyKeys = `
- {key: engineering, labels: {en: Engineering, es: Ingeniería, pt: Engenharia}}
- {key: data, labels: {en: Data, es: Datos, pt: Dados}}
- {key: design, labels: {en: Design, es: Diseño, pt: Design}}
- {key: sales, labels: {en: Sales, es: Ventas, pt: Vendas}}
`

const (
	pEngineering = `(?i)\bengineer`
	pData        = `(?i)\bdata\b`
	pDesigner    = `(?i)\bdesigner\b`
	pSales       = `(?i)\baccount executive\b`
	pDeptDesign  = `(?i)\bdesign\b`
	pDeptSales   = `(?i)\bsales\b`
)

var roleFamilyRules = strings.Join([]string{
	familyRule(pEngineering, "engineering"), familyRule(pData, "data"), familyRule(pDesigner, "design"),
	familyRule(pSales, "sales"), familyRule(pDeptDesign, "design"), familyRule(pDeptSales, "sales"),
}, "\n")

func familyRule(pattern, output string) string {
	return `- {kind: role_family, lang: en, pattern: "` + strings.ReplaceAll(
		pattern,
		`\`,
		`\\`,
	) + `", output: ` + output + "}"
}

// loadFamilies loads rules with the invented role-family taxonomy next to them.
func loadFamilies(t *testing.T, rules string) (*parse.Parser, error) {
	t.Helper()
	dir := writeData(t, rules, "[]")
	if err := os.MkdirAll(filepath.Join(dir, "taxonomy"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "taxonomy", "role_families.yaml"),
		[]byte(familyKeys),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	return parse.Load(os.DirFS(dir))
}

func familiesParser(t *testing.T) *parse.Parser {
	t.Helper()
	p, err := loadFamilies(t, roleFamilyRules)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p
}

func TestRoleFamily(t *testing.T) {
	p := familiesParser(t)
	tests := []struct {
		name       string
		in         parse.Input
		wantValue  string
		wantOrigin string
	}{
		{"department wins over the title", parse.Input{Department: "Engineering", Title: "Product Designer"},
			"engineering", "api"},
		{"title conflict is unknown", parse.Input{Title: "Senior Data Engineer"}, "unknown", ""},
		{
			"one title rule",
			parse.Input{Title: "Account Executive"},
			"sales",
			ruleID("role_family", "en", pSales, "sales"),
		},
		{"department with no rule falls to the title", parse.Input{Department: "Legal", Title: "Account Executive"},
			"sales", ruleID("role_family", "en", pSales, "sales")},
		{"description is never read", parse.Input{Title: "Office Wizard", Text: "Join our account executive team"},
			"unknown", ""},
		{"department conflict stops, no fall through to the title",
			parse.Input{Department: "Design Engineering", Title: "Account Executive"}, "unknown", ""},
		{"nothing matches", parse.Input{Title: "Office Wizard", Department: "Misc"}, "unknown", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Parse(tc.in).RoleFamily
			if got.Value != tc.wantValue || got.Origin != tc.wantOrigin {
				t.Errorf("RoleFamily = %+v, want value %q origin %q", got, tc.wantValue, tc.wantOrigin)
			}
			validate(t, p.Parse(tc.in))
		})
	}
}

func TestRoleFamilyLoadRefusesAnOutputOutsideTheTaxonomy(t *testing.T) {
	const secret = "SECRET-PATTERN-7"
	rules := familyRule(
		pData,
		"data",
	) + "\n" + `- {kind: role_family, lang: en, pattern: "` + secret + `", output: marketing}`
	_, err := loadFamilies(t, rules)
	if err == nil {
		t.Fatal("Load accepted an output that is not a taxonomy key")
	}
	if !strings.Contains(err.Error(), "parsing/rules.yaml: entry 2") {
		t.Errorf("error %q lacks the file and entry", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error shows the pattern: %v", err)
	}
}

func TestRoleFamilyNoRulesNeedsNoTaxonomy(t *testing.T) {
	p, err := parse.Load(os.DirFS(writeData(t, testRules, testFlags)))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := p.Parse(parse.Input{Title: "Account Executive", Department: "Sales"}).RoleFamily; got.Value != "unknown" {
		t.Errorf("RoleFamily = %+v, want unknown", got)
	}
}

// Go's \b counts only ASCII letters, so a rule that puts \b before an accented letter never matches at the start of
// the text or after a space. Run on the committed sample rules.
func TestSampleRules_AccentedExitoIsCustomerSuccess(t *testing.T) {
	p, err := parse.Load(os.DirFS("../../data-sample"))
	if err != nil {
		t.Fatalf("Load(data-sample): %v", err)
	}
	for title, want := range map[string]string{
		"Éxito del cliente":                 "customer_success",
		"Especialista de éxito del cliente": "customer_success",
		"Gerente de Atención al cliente":    "customer_success",
		"Analista inéxito del cliente":      "unknown",
		"Analista TI/soporte":               "customer_success",
		"Técnico (Soporte)":                 "customer_success",
		"Autosoporte Ninja":                 "unknown",
		"Soporteá Técnico Senior":           "unknown", // an accented letter right after the term is not a boundary
		"Analista de soporte":               "customer_success",
		"Soporte, equipo":                   "customer_success",
	} {
		got := p.Parse(parse.Input{Title: title}).RoleFamily
		if got.Value != want || (want != "unknown" && !strings.HasPrefix(got.Origin, "rule:")) {
			t.Errorf("%q: role family = %+v, want %q from a rule", title, got, want)
		}
	}
}
