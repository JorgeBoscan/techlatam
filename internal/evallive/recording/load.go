package recording

import (
	"errors"
	"slices"
)

// Loaded is a complete recording: its manifest and, per persona, every repeat in order.
type Loaded struct {
	Manifest Manifest
	Runs     map[string][]Run
}

// Load returns the recording of model under root only when it can stand in for a fresh run: the manifest names the
// model and effort asked for and the rules pool, and every persona has every repeat (0 repeats means as many as the
// manifest declares), all with the same non-empty job_ids list. Otherwise the error is an Absent with the reason;
// anything else is a damaged file.
func Load(root, model, effort string, personas []string, repeats int) (Loaded, error) {
	m, err := ReadManifest(root, model)
	if err != nil {
		return Loaded{}, err
	}

	if reason := mismatch(m, model, effort); reason != "" {
		return Loaded{}, Absent{reason}
	}

	if repeats == 0 {
		repeats = max(m.Repeats, 1)
	}

	if repeats != max(m.Repeats, 1) {
		return Loaded{}, Absent{ReasonIncomplete}
	}

	runs, err := loadRuns(root, model, personas, repeats)
	if err != nil {
		return Loaded{}, err
	}

	return Loaded{Manifest: m, Runs: runs}, nil
}

func mismatch(m Manifest, model, effort string) string {
	switch {
	case m.Model != model:
		return ReasonOtherModel
	case m.Effort != effort:
		return ReasonOtherEffort
	case m.Pool != PoolRules:
		return ReasonOtherPool
	}

	return ""
}

// AbsentReason is the reason of an Absent error, or "" for any other error (and for nil).
func AbsentReason(err error) string {
	var a Absent
	if errors.As(err, &a) {
		return a.Reason
	}

	return ""
}

// loadRuns reads every persona's repeats; they must all be there and hold the one list of job ids.
func loadRuns(root, model string, personas []string, repeats int) (map[string][]Run, error) {
	runs := map[string][]Run{}

	for _, p := range personas {
		for n := 1; n <= repeats; n++ {
			r, err := ReadRun(root, model, RunName(p, n))
			if err != nil {
				return nil, err
			}

			if len(r.JobIDs) == 0 || (n > 1 && !slices.Equal(r.JobIDs, runs[p][0].JobIDs)) {
				return nil, Absent{ReasonIncomplete}
			}

			runs[p] = append(runs[p], r)
		}
	}

	return runs, nil
}
