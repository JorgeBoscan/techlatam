package cvread

import (
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/httpapi"
)

// The block ends at its first closing brace, so a block without its own default never reads the next block's.
var apiTimeoutDefault = regexp.MustCompile(`(?s)variable "api_timeout" \{[^}]*?\bdefault\s*=\s*(\d+)`)

// TestCVBudgetIsUnderTheWriteDeadlineAndTheLambdaTimeout ties the three numbers that cut the CV answer in prod
// (1.3.2): the CV read's budget < the CV route's write deadline < the api function's timeout in every environment.
func TestCVBudgetIsUnderTheWriteDeadlineAndTheLambdaTimeout(t *testing.T) {
	if defaultTotal >= httpapi.CVWriteTimeout {
		t.Errorf("CV read budget %s must be under the CV write deadline %s", defaultTotal, httpapi.CVWriteTimeout)
	}

	for _, env := range []string{"dev", "prod"} {
		src, err := fs.ReadFile(os.DirFS("../../../infra/envs"), env+"/variables_limits.tf")
		if err != nil {
			t.Fatal(err)
		}

		m := apiTimeoutDefault.FindSubmatch(src)
		if m == nil {
			t.Fatalf("%s: no api_timeout default found", env)
		}

		secs, _ := strconv.Atoi(string(m[1]))
		if timeout := time.Duration(secs) * time.Second; httpapi.CVWriteTimeout >= timeout {
			t.Errorf("%s: CV write deadline %s must be under api_timeout %s", env, httpapi.CVWriteTimeout, timeout)
		}
	}
}
