package pass

import "errors"

// The exit codes are cmd/ingest's; these tests only need to tell a start failure (2) from a run failure (1).
const (
	exitRunFailed     = 1
	exitStartupFailed = 2
)

func exitCode(err error) int {
	var start *StartupError
	if errors.As(err, &start) {
		return exitStartupFailed
	}
	return exitRunFailed
}
