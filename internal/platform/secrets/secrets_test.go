package secrets_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/config"
	"github.com/JorgeBoscan/techlatam/internal/platform/secrets"
)

var _ secrets.Secrets = (*secrets.ConfigSecrets)(nil) // compile-time interface conformance.

func TestAIProviderAPIKey_FromTheValueOrTheParameter(t *testing.T) {
	ctx := context.Background()

	t.Run("unset is not configured, never an error", func(t *testing.T) {
		got, err := secrets.New(&config.Config{}, nil).AIProviderAPIKey(ctx)
		if got != "" || err != nil {
			t.Errorf("= %q, %v; want empty and no error", got, err)
		}
	})

	t.Run("a plain value is returned as is and no parameter is read", func(t *testing.T) {
		read := func(context.Context, string) (string, error) { t.Error("parameter read"); return "", nil }
		got, err := secrets.New(&config.Config{AIProviderAPIKey: "fake-test-key"}, read).AIProviderAPIKey(ctx)
		if got != "fake-test-key" || err != nil {
			t.Errorf("= %q, %v", got, err)
		}
	})

	t.Run("a parameter is read once and kept", func(t *testing.T) {
		calls := 0
		read := func(_ context.Context, name string) (string, error) {
			calls++
			if name != "/p/key" {
				t.Errorf("read %q", name)
			}

			return " from-ssm \n", nil
		}
		s := secrets.New(&config.Config{AIProviderAPIKeyParameter: "/p/key"}, read)

		for range 3 {
			if got, err := s.AIProviderAPIKey(ctx); got != "from-ssm" || err != nil {
				t.Fatalf("= %q, %v", got, err)
			}
		}

		if calls != 1 {
			t.Errorf("read %d times, want 1", calls)
		}
	})
}

func TestAISubjectKeySecret_ReadsItsOwnParameter(t *testing.T) {
	read := func(_ context.Context, name string) (string, error) { return "value-of-" + name, nil }
	s := secrets.New(
		&config.Config{AIProviderAPIKeyParameter: "/p/key", AISubjectKeySecretParameter: "/p/subject"},
		read,
	)

	if got, err := s.AISubjectKeySecret(context.Background()); got != "value-of-/p/subject" || err != nil {
		t.Errorf("= %q, %v", got, err)
	}
}

func TestParameter_AFailedReadIsRetriedAndNeverLeaksAValue(t *testing.T) {
	fail := true
	read := func(context.Context, string) (string, error) {
		if fail {
			return "", errors.New("parameter /p/key: read failed")
		}

		return "ok", nil
	}
	s := secrets.New(&config.Config{AIProviderAPIKeyParameter: "/p/key"}, read)

	got, err := s.AIProviderAPIKey(context.Background())
	if err == nil || got != "" || !strings.Contains(err.Error(), "/p/key") {
		t.Fatalf("= %q, %v; want an error naming the parameter", got, err)
	}

	fail = false

	if got, err = s.AIProviderAPIKey(context.Background()); got != "ok" || err != nil {
		t.Errorf("after recovery = %q, %v", got, err)
	}
}

func TestParameter_AnEmptyValueIsAnError(t *testing.T) {
	read := func(context.Context, string) (string, error) { return "  ", nil }
	if _, err := secrets.New(&config.Config{AIProviderAPIKeyParameter: "/p/key"}, read).
		AIProviderAPIKey(context.Background()); err == nil {
		t.Error("an empty parameter value was accepted")
	}
}
