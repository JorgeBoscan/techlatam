package greenhouse

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// An admin-added board id is one path segment of the endpoint on greenhouse's fixed host (v1-41).
func TestBoardIDsStayOnTheFixedHost(t *testing.T) {
	sourcetest.AssertBoardIDsStayOnHost(t, "greenhouse", endpointTemplate, "boards-api.greenhouse.io")
}
