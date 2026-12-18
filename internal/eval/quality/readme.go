package quality

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
)

// The README holds the generated section between these two lines; nothing else in it is touched.
const (
	StartMarker = "<!-- quality:start -->"
	EndMarker   = "<!-- quality:end -->"
	minus       = "−"
)

type row struct{ name, path string }

// Block renders the README section for the newest release, with the change in points since the one before it.
// The same input always gives the same text.
func Block(releases []Release) string {
	if len(releases) == 0 {
		return "No release has quality numbers yet.\n"
	}
	cur := releases[len(releases)-1]
	var prev Metrics
	since := ""
	if len(releases) > 1 {
		p := releases[len(releases)-2]
		prev, since = p.Metrics, ", change in points since "+p.Version
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Release %s%s. Every job in the test set is invented: the numbers show regressions between rule "+
		"versions, not real-world accuracy.\n\n", cur.Version, since)
	table(&b, cur.Metrics, prev, []string{"features", "requirements"}, []string{"accuracy", "unknown_share"},
		"| Parser field | Accuracy | Unknown share |")
	table(&b, cur.Metrics, prev, []string{"regions"}, []string{"precision", "recall"},
		"| Region | Precision | Recall |")
	table(&b, cur.Metrics, prev, []string{"ranking"}, []string{"p_at_10", "ndcg_at_10"},
		"| Persona | P@10 | NDCG@10 |")
	fmt.Fprintf(&b, "Country accuracy: %s\n", cell("country_accuracy", cur.Metrics, prev))
	return b.String()
}

// table writes one Markdown table. A row is every path under one of the groups, minus its last segment; the columns
// are the last segments. The first header cell names the rows.
func table(b *strings.Builder, cur, prev Metrics, groups, cols []string, header string) {
	b.WriteString(header + "\n|---|---|---|\n")
	for _, row := range rows(cur, groups, cols[0]) {
		fmt.Fprintf(b, "| %s | %s | %s |\n", row.name,
			cell(row.path+"."+cols[0], cur, prev), cell(row.path+"."+cols[1], cur, prev))
	}
	b.WriteString("\n")
}

// rows lists, sorted, every path in cur that belongs to one of the groups and ends in the given column.
func rows(cur Metrics, groups []string, col string) []row {
	var out []row
	for path := range cur {
		base, ok := strings.CutSuffix(path, "."+col)
		if !ok {
			continue
		}
		for _, g := range groups {
			if name, ok := strings.CutPrefix(base, g+"."); ok {
				out = append(out, row{name: name, path: base})
			}
		}
	}
	slices.SortFunc(out, func(a, b row) int { return strings.Compare(a.path, b.path) })
	return out
}

// cell is a value as a percentage with one decimal, and its change in points where the previous release has it.
func cell(path string, cur, prev Metrics) string {
	v := cur[path]
	if v == nil {
		return "n/a"
	}
	s := fmt.Sprintf("%.1f%%", *v*100)
	p := prev[path]
	if p == nil {
		return s
	}
	d := math.Round((*v-*p)*1000) / 10
	switch {
	case d > 0:
		return fmt.Sprintf("%s (+%.1f)", s, d)
	case d < 0:
		return fmt.Sprintf("%s (%s%.1f)", s, minus, -d)
	}
	return s + " (=)"
}

// Splice puts block between the markers of readme. It is an error when a marker is missing.
func Splice(readme, block string) (string, error) {
	start := strings.Index(readme, StartMarker)
	end := strings.Index(readme, EndMarker)
	if start < 0 || end < start {
		return "", fmt.Errorf("README.md needs %s and then %s", StartMarker, EndMarker)
	}
	return readme[:start+len(StartMarker)] + "\n" + block + readme[end:], nil
}

// Stale reports whether the README section differs from what the release files in evalsDir generate.
func Stale(readmePath, evalsDir string) (bool, error) {
	want, got, err := render(readmePath, evalsDir)
	return want != got, err
}

// Write regenerates the README section from the release files in evalsDir.
func Write(readmePath, evalsDir string) error {
	want, got, err := render(readmePath, evalsDir)
	if err != nil || want == got {
		return err
	}
	return os.WriteFile(readmePath, []byte(want), 0o600) // an existing file keeps its mode
}

// render returns the README as it should be and as it is.
func render(readmePath, evalsDir string) (want, got string, err error) {
	raw, err := os.ReadFile(readmePath) // #nosec G304 -- a flag of this developer tool
	if err != nil {
		return "", "", fmt.Errorf("read %s: %w", readmePath, err)
	}
	releases, err := Load(evalsDir)
	if err != nil {
		return "", "", err
	}
	want, err = Splice(string(raw), Block(releases))
	return want, string(raw), err
}
