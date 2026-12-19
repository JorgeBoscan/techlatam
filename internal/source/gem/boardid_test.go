package gem

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// An admin-added board id is one path segment of the endpoint on gem's fixed host (v1-41).
func TestBoardIDsStayOnTheFixedHost(t *testing.T) {
	sourcetest.AssertBoardIDsStayOnHost(t, "gem", endpointTemplate, "api.gem.com")
}
