package functions_test

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

// TestTrailingSlashFunction runs the CloudFront Function's JavaScript test
// with Node's built-in runner (no dependencies); Node is already needed for
// the website.
func TestTrailingSlashFunction(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatal("node is needed to test the CloudFront Function")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "node", "--test", "trailing-slash.test.js").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
