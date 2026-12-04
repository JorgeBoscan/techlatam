package geotest

import (
	"slices"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
)

// TestEveryDatasetHasWorkModeWords: the rules skip "(Hybrid)" in "Chile (Hybrid)" as a work-mode word, read from
// the dataset like every other word, so each dataset must carry hybrid and onsite words (English at least).
func TestEveryDatasetHasWorkModeWords(t *testing.T) {
	names := make([]string, 0, len(datasets))
	for name := range datasets {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		g, err := dataset(name)
		if err != nil {
			t.Fatalf("dataset %s: %v", name, err)
		}
		for text, word := range map[string]string{"Chile (Hybrid)": "Hybrid", "Chile (on-site)": "on-site"} {
			ranges := g.Find(geo.KindWorkMode, text)
			if len(ranges) != 1 || text[ranges[0][0]:ranges[0][1]] != word {
				t.Errorf("dataset %s: Find(work_mode, %q) = %v, want %q", name, text, ranges, word)
			}
		}
	}
}
