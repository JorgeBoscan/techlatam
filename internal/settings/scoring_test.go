package settings_test

import (
	"strings"
	"testing"
)

// A weights file that passes its schema but fails the scorer's own checks is
// refused when the set loads, not served later as 503s. The problem names the
// file only, never a family or a value from it.
func TestLoad_ScoringChecksRunAtLoad(t *testing.T) {
	for name, tc := range map[string][2]string{
		"maxima do not add up to 100": {"role_title: 25, skills: 30", "role_title: 26, skills: 30"},
		"medium above high": {
			"confidence: {high: 0.75, medium: 0.5}", "confidence: {high: 0.5, medium: 0.75}",
		},
		"default family unknown": {"default_family: software_engineering", "default_family: product_design"},
	} {
		t.Run(name, func(t *testing.T) {
			ps := problems(t, edit(t, "scoring/weights.yaml", tc[0], tc[1]))
			if !has(ps, "scoring/weights.yaml", "", "scoring checks") {
				t.Fatalf("want a scoring/weights.yaml problem from the scoring checks, got %+v", ps)
			}
			for _, p := range ps {
				text := p.Rule + p.Path
				if strings.Contains(text, "software_engineering") || strings.Contains(text, "product") {
					t.Fatalf("the problem names a family from the file: %+v", p)
				}
			}
		})
	}
}
