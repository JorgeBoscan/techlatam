package httpapi

import (
	"testing"
)

// privacyWhilePaused are the tailoring routes that stay open in a pause: the withdrawal is a data right and the state
// read shows it (v1-46). The others call the model or record a consent, so a pause stops them.
var privacyWhilePaused = map[string]bool{"DELETE /v1/tailor/consent": true, "GET /v1/tailor": true}

// The tailoring routes (F22) call the model or record a consent, so a pause stops them: none is on the allowlist
// (an addition there would also have to be told to wantAllowed), except the two privacyWhilePaused.
func TestKillSwitch_TailoringRoutesArePausedByDefault(t *testing.T) {
	h, _ := pauseChain(userSession, always)

	for _, route := range tailorRoutes {
		key := route.Method + " " + route.Path
		if privacyWhilePaused[key] {
			if rec := call(h, route.Method, dummyPathParams(route.Path), ""); rec.Code != reached {
				t.Errorf("%s while paused: %d, want it served (%d)", key, rec.Code, reached)
			}

			continue
		}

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
