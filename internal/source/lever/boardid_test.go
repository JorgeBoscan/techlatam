package lever

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/source/sourcetest"
)

// An admin-added board id is one path segment of the endpoint on lever's fixed host (v1-41).
func TestBoardIDsStayOnTheFixedHost(t *testing.T) {
	sourcetest.AssertBoardIDsStayOnHost(t, "lever", endpointTemplate, "api.lever.co")
}
