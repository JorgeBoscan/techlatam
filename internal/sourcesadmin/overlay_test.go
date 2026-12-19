package sourcesadmin_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// A source an admin switched off (a pending change, not yet in the data repo) shows Disabled in the list and its
// re-run is refused as disabled: the Sources tab reads the set with the overlay on.
func TestOverlay_ASwitchedOffSourceShowsDisabledAndCannotBeRerun(t *testing.T) {
	r := newRig(t, loadSample(t, nil))
	r.exec(t, `INSERT INTO source_overrides (source, enabled, updated_by) VALUES ('lever', false, $1)`, uuid.New())

	got, err := r.svc.List(context.Background(), r.admin)
	if err != nil {
		t.Fatal(err)
	}

	enabled := map[string]bool{}
	for _, s := range got.Sources {
		enabled[s.Source] = s.Enabled
	}

	if enabled["lever"] || !enabled["greenhouse"] {
		t.Errorf("enabled = %v, want lever off and greenhouse on", enabled)
	}

	_, err = r.svc.Rerun(context.Background(), r.admin, "lever")
	if c := conflictOf(t, err); c.Reason != "disabled" {
		t.Errorf("reason = %q, want disabled", c.Reason)
	}

	if r.starter.count() != 0 {
		t.Error("a switched-off source started")
	}
}
