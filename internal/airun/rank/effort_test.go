package rank_test

import "testing"

// The ranking call asks for the reasoning effort in settings (ai.rank_reasoning_effort), on every attempt including
// the retry; absent, it sends none so the model keeps its own default (v1-12).
func TestRunRanking_TheRequestCarriesTheConfiguredReasoningEffort(t *testing.T) {
	for name, tc := range map[string]struct{ set, want string }{
		"set to none": {"none", "none"},
		"set to low":  {"low", "low"},
		"absent":      {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			u := e.readyUser(fakeGoogleID, false)
			e.set.global.AI.RankReasoningEffort = tc.set
			e.llm.answers = []fakeAnswer{{json: `not even close`}, e.validAnswer()} // the first forces the retry

			e.startOK(u)

			if len(e.llm.requests) != 2 {
				t.Fatalf("%d model calls, want the first and one retry", len(e.llm.requests))
			}

			for i, req := range e.llm.requests {
				if req.ReasoningEffort != tc.want {
					t.Errorf("call %d sent effort %q, want %q", i+1, req.ReasoningEffort, tc.want)
				}
			}
		})
	}
}
