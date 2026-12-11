package httpapi

import (
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// The block ends at its first closing brace, so a block without its own default never reads the next block's.
var apiTimeoutDefault = regexp.MustCompile(`(?s)variable "api_timeout" \{[^}]*?\bdefault\s*=\s*(\d+)`)

// The CV route's write deadline and the CV read's budget derive from the api function's timeout alone.
func TestCVTimeouts_DeriveFromTheAPITimeout(t *testing.T) {
	for api, want := range map[time.Duration][2]time.Duration{
		29 * time.Second: {28 * time.Second, 25 * time.Second},
		20 * time.Second: {19 * time.Second, 16 * time.Second},
		4 * time.Second:  {0, 0}, // no budget left: nothing
	} {
		if write, budget := CVTimeouts(api); write != want[0] || budget != want[1] {
			t.Errorf("CVTimeouts(%s) = %s, %s; want %s, %s", api, write, budget, want[0], want[1])
		}
	}
}

// Every environment's api_timeout stays under API Gateway's ~30 s and leaves the CV read a budget.
func TestAPITimeout_EveryEnvironmentIsUnderTheGateway(t *testing.T) {
	for _, env := range []string{"dev", "prod"} {
		src, err := fs.ReadFile(os.DirFS("../../infra/envs"), env+"/variables_limits.tf")
		if err != nil {
			t.Fatal(err)
		}

		m := apiTimeoutDefault.FindSubmatch(src)
		if m == nil {
			t.Fatalf("%s: no api_timeout default found", env)
		}

		secs, _ := strconv.Atoi(string(m[1]))
		if secs >= 30 {
			t.Errorf("%s: api_timeout %d s is not under the gateway's ~30 s", env, secs)
		}

		if _, budget := CVTimeouts(time.Duration(secs) * time.Second); budget <= 0 {
			t.Errorf("%s: api_timeout %d s leaves the CV read no budget", env, secs)
		}
	}
}
