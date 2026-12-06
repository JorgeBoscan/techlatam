package taxonomy_test

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/JorgeBoscan/techlatam/internal/schema"
	"github.com/JorgeBoscan/techlatam/internal/taxonomy"
)

func validator(t *testing.T) *schema.Validator {
	t.Helper()

	v, err := schema.New()
	if err != nil {
		t.Fatal(err)
	}

	return v
}

func loadFS(t *testing.T, files map[string]string) (*taxonomy.Vocabulary, error) {
	t.Helper()

	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}

	return taxonomy.Load(fsys, validator(t))
}

func TestLoad_Sample(t *testing.T) {
	voc, err := taxonomy.Load(os.DirFS("../../data-sample"), validator(t))
	if err != nil {
		t.Fatal(err)
	}

	if got, ok := voc.Canonical("k8s"); !ok || got != "Kubernetes" {
		t.Errorf("Canonical(k8s) = %q, %v, want Kubernetes", got, ok)
	}

	if got, ok := voc.Canonical("  GOLANG "); !ok || got != "Go" {
		t.Errorf("Canonical(GOLANG) = %q, %v, want Go (alias, case-folded)", got, ok)
	}

	if got, ok := voc.Canonical("postgresql"); !ok || got != "PostgreSQL" {
		t.Errorf("Canonical(postgresql) = %q, %v, want PostgreSQL", got, ok)
	}

	if _, ok := voc.Canonical("Temporal"); ok {
		t.Error("Canonical(Temporal) resolved, want unknown")
	}

	if n := len(voc.Families()); n != 15 {
		t.Errorf("Families = %d, want the 15 of ARCHITECTURE §9", n)
	}
}

func TestRelated_IsSymmetricAndZeroWhenNone(t *testing.T) {
	voc, err := taxonomy.Load(os.DirFS("../../data-sample"), validator(t))
	if err != nil {
		t.Fatal(err)
	}

	if a, b := voc.Related("Java", "Kotlin"), voc.Related("kotlin", "JAVA"); a != 0.7 || b != 0.7 {
		t.Errorf("Related(Java, Kotlin) = %v, reverse %v, want 0.7 both ways", a, b)
	}

	if got := voc.Related("golang", "k8s"); got != 0.4 { // through aliases
		t.Errorf("Related(golang, k8s) = %v, want 0.4", got)
	}

	if got := voc.Related("Java", "Figma"); got != 0 {
		t.Errorf("Related(Java, Figma) = %v, want 0", got)
	}
}

func TestLabel(t *testing.T) {
	voc, err := taxonomy.Load(os.DirFS("../../data-sample"), validator(t))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct{ skill, locale, want string }{
		{"User research", "es", "Investigación de usuarios"},
		{"User research", "pt", "Pesquisa com usuários"},
		{"user research", "en", "User research"},
		{"Go", "fr", "Go"},                   // no such locale: the name
		{"NoSuchSkill", "es", "NoSuchSkill"}, // no entry: the name
	}

	for _, tc := range tests {
		if got := voc.Label(tc.skill, tc.locale); got != tc.want {
			t.Errorf("Label(%q, %q) = %q, want %q", tc.skill, tc.locale, got, tc.want)
		}
	}
}

func TestLoad_OptionalFiles(t *testing.T) {
	voc, err := loadFS(t, map[string]string{"taxonomy/skills.yaml": "- Go\n- Java\n"})
	if err != nil {
		t.Fatal(err)
	}

	if got := voc.Label("Go", "es"); got != "Go" {
		t.Errorf("a missing labels file must fall back to the name, got %q", got)
	}

	if len(voc.Families()) != 0 {
		t.Error("a missing role_families.yaml must give no families")
	}

	if got := voc.Related("Go", "Java"); got != 0 {
		t.Errorf("no relations file: Related = %v, want 0", got)
	}

	empty, err := loadFS(t, nil)
	if err != nil {
		t.Fatalf("an empty folder must load as an empty vocabulary: %v", err)
	}

	if _, ok := empty.Canonical("Go"); ok {
		t.Error("an empty vocabulary resolved Go")
	}
}

func TestLoad_Errors(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"labels not a map", map[string]string{"taxonomy/skill_labels.yaml": "- Go\n"}, "skill_labels"},
		{
			"label for another language",
			map[string]string{"taxonomy/skill_labels.yaml": "Go: {fr: Aller}\n"},
			"skill_labels",
		},
		{"family without labels", map[string]string{"taxonomy/role_families.yaml": "- {key: data}\n"}, "role_families"},
		{
			"alias of a skill that is not listed",
			map[string]string{"taxonomy/skills.yaml": "- Go\n", "taxonomy/skill_aliases.yaml": "k8s: Kubernetes\n"},
			"skill_aliases",
		},
		{
			"relation naming a skill that is not listed",
			map[string]string{
				"taxonomy/skills.yaml": "- Go\n- Kubernetes\n- Docker\n",
				"taxonomy/skill_relations.yaml": "- {a: Docker, b: Kubernetes, weight: 0.4}\n" +
					"- {a: Go, b: Golang, weight: 0.9}\n",
			},
			"skill_relations.yaml: entry 2",
		},
		{
			"relation naming an alias instead of the skill",
			map[string]string{
				"taxonomy/skills.yaml":          "- Kubernetes\n- Docker\n",
				"taxonomy/skill_aliases.yaml":   "k8s: Kubernetes\n",
				"taxonomy/skill_relations.yaml": "- {a: Docker, b: k8s, weight: 0.4}\n",
			},
			"skill_relations.yaml: entry 1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadFS(t, tc.files)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v, want it to name %q", err, tc.want)
			}
		})
	}
}

func TestMentions(t *testing.T) {
	voc, err := taxonomy.Load(os.DirFS("../../data-sample"), validator(t))
	if err != nil {
		t.Fatal(err)
	}

	for text, want := range map[string]bool{
		"We use Go.":              true,
		"We run k8s in prod":      true,
		"Experience with GOLANG":  true,
		"Postgres or PostgreSQL?": true,
		"Google Cloud":            false,
		"":                        false,
		"a friendly team":         false,
	} {
		if got := voc.Mentions(text); got != want {
			t.Errorf("Mentions(%q) = %v, want %v", text, got, want)
		}
	}
}
