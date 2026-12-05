package lambdarun

import "testing"

func TestActive(t *testing.T) {
	t.Setenv("AWS_LAMBDA_RUNTIME_API", "")
	if Active() {
		t.Fatal("Active() = true without AWS_LAMBDA_RUNTIME_API")
	}
	t.Setenv("AWS_LAMBDA_RUNTIME_API", "127.0.0.1:9001")
	if !Active() {
		t.Fatal("Active() = false with AWS_LAMBDA_RUNTIME_API set")
	}
}
