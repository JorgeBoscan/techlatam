package geo_test

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/geo"
	"github.com/JorgeBoscan/techlatam/internal/geotest"
)

// TestEligibilityRules runs the shared suite against the registered evaluator. It is skipped only while the
// maintainer's rules.go (WP05) does not exist. Once it does, geo.Current must not be geo.Unknown and the suite
// must pass: a rules.go that forgets to register Evaluate fails here instead of being skipped.
func TestEligibilityRules(t *testing.T) {
	if _, err := os.Stat("rules.go"); errors.Is(err, fs.ErrNotExist) {
		// Until the rules exist, Current must be the safe Unknown evaluator, not some other one.
		if got := geo.Current(); got.Version != geo.Unknown.Version {
			t.Errorf("no rules.go, but geo.Current is %q, want %q", got.Version, geo.Unknown.Version)
		}
		// A real gazetteer where Chile resolves, so that an evaluator that only borrows Unknown's version fails.
		g, loadErr := geo.Load(os.DirFS("../../data-sample"))
		if loadErr != nil {
			t.Fatalf("Load(data-sample): %v", loadErr)
		}
		if p := g.Lookup("Chile"); p.Kind != geo.CountryPlace || p.Country != "CL" {
			t.Fatalf("data-sample does not resolve Chile: %+v", p)
		}
		res := geo.Decide(g, geo.Current(), geo.Input{Locations: []string{"Chile"}, WorkMode: "remote"}, nil)
		if res.Status != geo.StatusUnknown || len(res.Countries) != 0 {
			t.Errorf("no rules.go, but Decide through Current gave %+v", res.Eligibility)
		}
		t.Skip("rules.go does not exist yet: the eligibility rules are written by the maintainer (WP05)")
	} else if err != nil {
		t.Fatal(err)
	}
	current := geo.Current()
	if current.Version == geo.Unknown.Version {
		t.Fatal("rules.go exists but geo.Current is still geo.Unknown: register Evaluate in init")
	}
	for _, err := range geotest.Check(current) {
		t.Error(err)
	}
}
