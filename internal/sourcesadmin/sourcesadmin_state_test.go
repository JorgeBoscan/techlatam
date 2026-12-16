package sourcesadmin_test

import (
	"context"
	"log/slog"
	"testing"
	"testing/fstest"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/sourcesadmin"
)

// The service's clock for the state tests: every run and re-run time below is an offset from it.
var stateNow = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

// runRow is the source_runs row of a case: when it began and finished, as offsets from the re-run time R.
type runRow struct {
	started  time.Duration // offset from R
	finished *time.Duration
}

func after(d time.Duration) *time.Duration { return &d }

// seedRerun writes the accepted re-run's audit row at an explicit time (the service reads it back as R).
func (r *rig) seedRerun(t *testing.T, source string, at time.Time) {
	t.Helper()
	r.exec(t, `INSERT INTO admin_audit (id, admin_user_id, action, target_type, target_id, reason, created_at)
		VALUES (gen_random_uuid(), $1, 'source.rerun', 'source', $2, 'manual re-run', $3)`, r.admin, source, at)
}

func (r *rig) seedLeverRun(t *testing.T, started time.Time, finished *time.Time) {
	t.Helper()
	r.exec(t, `INSERT INTO source_runs (source, started_at, finished_at, outcome) VALUES ('lever', $1, $2, 'ok')`,
		started, finished)
}

func (r *rig) leverStatus(t *testing.T) sourcesadmin.Status {
	t.Helper()

	list, err := r.svc.List(context.Background(), r.admin)
	if err != nil {
		t.Fatal(err)
	}

	for _, st := range list.Sources {
		if st.Source == "lever" {
			return st
		}
	}

	t.Fatal("no lever in the list")

	return sourcesadmin.Status{}
}

// FR-001, FR-003: the re-run state is derived from the accepted re-run at R and the source's run row, on a fixed
// clock. The boundaries are pinned: a run that began exactly at R counts, and the request is dropped from exactly
// R plus the maximum event age, not a moment before.
func TestList_TheRerunStateIsDerivedFromTheRequestAndTheRunRow(t *testing.T) {
	cases := []struct {
		name string
		age  time.Duration // now - R
		run  *runRow
		want string // "" = no rerun object
	}{
		{"just accepted, no run row", time.Minute, nil, sourcesadmin.RerunStarting},
		{
			"accepted, the old run is from before it",
			time.Minute,
			&runRow{started: -time.Hour, finished: after(-50 * time.Minute)},
			sourcesadmin.RerunStarting,
		},
		{"still starting one microsecond before the maximum event age", maxEventAge - time.Microsecond, nil,
			sourcesadmin.RerunStarting},
		{"dropped at exactly the maximum event age", maxEventAge, nil, sourcesadmin.RerunDropped},
		{"dropped well after it", 3 * time.Hour, &runRow{started: -time.Hour, finished: after(-50 * time.Minute)},
			sourcesadmin.RerunDropped},
		{"running: a run began after the request and is unfinished", 5 * time.Minute, &runRow{started: time.Minute},
			sourcesadmin.RerunRunning},
		{"running: it began exactly at the request", 5 * time.Minute, &runRow{started: 0}, sourcesadmin.RerunRunning},
		{"running past the maximum event age is still running, not dropped", 90 * time.Minute,
			&runRow{started: 80 * time.Minute}, sourcesadmin.RerunRunning},
		{"finished: the row shows the new last run", 10 * time.Minute,
			&runRow{started: time.Minute, finished: after(5 * time.Minute)}, ""},
		{"a scheduled run after the request clears dropped (finished)", 3 * time.Hour,
			&runRow{started: 2 * time.Hour, finished: after(2*time.Hour + 10*time.Minute)}, ""},
		{"a scheduled run after the request is running, not dropped", 3 * time.Hour,
			&runRow{started: 3*time.Hour - 5*time.Minute}, sourcesadmin.RerunRunning},
		{"a run that began after the request and was interrupted shows nothing", 3 * time.Hour,
			&runRow{started: 2 * time.Hour}, ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRigAt(t, loadSample(t, nil), func() time.Time { return stateNow })
			requested := stateNow.Add(-c.age)
			r.seedRerun(t, "lever", requested)

			if c.run != nil {
				var fin *time.Time
				if c.run.finished != nil {
					f := requested.Add(*c.run.finished)
					fin = &f
				}

				r.seedLeverRun(t, requested.Add(c.run.started), fin)
			}

			got := r.leverStatus(t).Rerun

			switch {
			case c.want == "" && got != nil:
				t.Errorf("rerun = %+v, want none", got)
			case c.want != "" && (got == nil || got.State != c.want || !got.RequestedAt.Equal(requested)):
				t.Errorf("rerun = %+v, want %s requested at %v", got, c.want, requested)
			}
		})
	}
}

func TestList_ASourceNeverReRunByHandHasNoRerunState(t *testing.T) {
	r := newRigAt(t, loadSample(t, nil), func() time.Time { return stateNow })
	r.seedLeverRun(t, stateNow.Add(-time.Minute), nil)

	if got := r.leverStatus(t).Rerun; got != nil {
		t.Errorf("rerun = %+v, want none: a scheduled run is not a re-run", got)
	}
}

func disableLever(note string) func(fstest.MapFS) {
	return func(m fstest.MapFS) {
		raw := string(m["settings/sites/lever.yaml"].Data) + "\nenabled: false\n"
		if note != "" {
			raw += "note: " + note + "\n"
		}

		m["settings/sites/lever.yaml"] = &fstest.MapFile{Data: []byte(raw)}
	}
}

// FR-007: a disabled source carries the data's note and shows no re-run state, whatever was queued before it was
// switched off; its Overview row says disabled too.
func TestList_ADisabledSourceHasItsNoteAndNoRerunState(t *testing.T) {
	r := newRigAt(
		t,
		loadSample(t, disableLever("Paused while we review its terms")),
		func() time.Time { return stateNow },
	)
	r.seedRerun(t, "lever", stateNow.Add(-time.Minute))

	st := r.leverStatus(t)
	if st.Enabled || st.Note != "Paused while we review its terms" || st.Rerun != nil {
		t.Errorf("lever = %+v, want disabled with its note and no rerun", st)
	}

	r = newRigAt(t, loadSample(t, disableLever("")), func() time.Time { return stateNow })
	r.seedLeverRun(t, stateNow.Add(-2*time.Hour), nil)

	st = r.leverStatus(t)
	if st.Enabled || st.Note != "" || st.Run == nil || st.Run.Enabled {
		t.Errorf("lever = %+v (run %+v), want disabled, no note, and a run row that says disabled", st, st.Run)
	}
}

// An enabled source never shows its note: the note answers "why is it off".
func TestList_AnEnabledSourceShowsNoNote(t *testing.T) {
	r := newRigAt(t, loadSample(t, func(m fstest.MapFS) {
		m["settings/sites/lever.yaml"] = &fstest.MapFile{
			Data: append(m["settings/sites/lever.yaml"].Data, []byte("\nnote: old\n")...),
		}
	}), func() time.Time { return stateNow })
	r.seedLeverRun(t, stateNow.Add(-time.Minute), nil)

	if st := r.leverStatus(t); !st.Enabled || st.Note != "" || st.Run.Note != "" {
		t.Errorf("lever = %+v, want enabled with no note", st)
	}
}

func TestNew_RequiresAPositiveMaxEventAge(t *testing.T) {
	r := newRig(t, loadSample(t, nil))

	for _, age := range []time.Duration{0, -time.Hour} {
		if _, err := sourcesadmin.New(sourcesadmin.Config{
			Pool: r.pool, Settings: fakeSettings{loadSample(t, nil)}, Starter: r.starter, Log: slog.Default(),
			MaxEventAge: age,
		}); err == nil {
			t.Errorf("New with a maximum event age of %v = nil error, want one", age)
		}
	}
}
