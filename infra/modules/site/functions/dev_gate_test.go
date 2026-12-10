package functions_test

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

// TestDevGateFunction runs the CloudFront dev gate function's JavaScript test
// with Node's built-in runner (no dependencies); Node is already needed for
// the website.
func TestDevGateFunction(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatal("node is needed to test the CloudFront Function")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "node", "--test", "dev-gate.test.js").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
