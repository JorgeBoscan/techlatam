package httpapi

import (
	"testing"
)

// The four tailoring routes (F22) call the model or record a consent, so a pause stops them: none is on the allowlist
// (an addition there would also have to be told to wantAllowed).
func TestKillSwitch_TailoringRoutesArePausedByDefault(t *testing.T) {
	h, _ := pauseChain(userSession, always)

	for _, route := range tailorRoutes {
		key := route.Method + " " + route.Path
		if pauseAllowlist[key] || wantAllowed[key] {
			t.Errorf("%s is on the pause allowlist", key)
		}

		assertPaused(t, key, call(h, route.Method, dummyPathParams(route.Path), ""))
	}

	open, _ := pauseChain(userSession, never)

	for _, route := range tailorRoutes {
		if rec := call(open, route.Method, dummyPathParams(route.Path), ""); rec.Code != reached {
			t.Errorf("%s %s while running: %d, want it served (%d)", route.Method, route.Path, rec.Code, reached)
		}
	}
}
