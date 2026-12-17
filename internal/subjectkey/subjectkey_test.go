package subjectkey_test

import (
	"encoding/hex"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/auth"
	"github.com/JorgeBoscan/techlatam/internal/subjectkey"
)

// TestKey_KnownVector pins the bytes: ai_usage and consent_receipts rows written earlier are found again only while
// these never change. The expected hex was made with `openssl dgst -sha256 -hmac` before the code moved here.
func TestKey_KnownVector(t *testing.T) {
	got := hex.EncodeToString(subjectkey.Key("fixed-test-secret", "109876543210"))

	const want = "eceb6938748ee0210d0f31a7bb4cdeafd8e080e14a7b74254a127af5b793e7e4"
	if got != want {
		t.Fatalf("Key = %s, want %s", got, want)
	}
}

// TestFingerprint_KnownVector pins the fingerprint, and that it is not the secret nor a prefix of the key.
func TestFingerprint_KnownVector(t *testing.T) {
	got := subjectkey.Fingerprint("fixed-test-secret")

	const want = "02dc61e4dcfc0687" // first 8 bytes of HMAC-SHA256(secret, "techlatam-subject-key-id")
	if got != want {
		t.Fatalf("Fingerprint = %s, want %s", got, want)
	}

	if subjectkey.Fingerprint("another-secret") == got {
		t.Error("two secrets gave the same fingerprint")
	}
}

func TestGoogleID(t *testing.T) {
	session := auth.Identity{Method: auth.MethodSession, ExternalID: "from-token"}
	cases := []struct {
		name     string
		id       auth.Identity
		username string
		want     string
	}{
		{"the verified token's id comes first", session, "Google_from-name", "from-token"},
		{"the user name is the fallback", auth.Identity{Method: auth.MethodSession}, "Google_from-name", "from-name"},
		{"no id for a token on another method", auth.Identity{ExternalID: "x"}, "Google_from-name", "from-name"},
		{"no id at all", auth.Identity{}, "dev:user", ""},
		{"no id for a non-Google user name", auth.Identity{}, "SignInWithApple_1", ""},
	}

	for _, c := range cases {
		if got := subjectkey.GoogleID(c.id, c.username); got != c.want {
			t.Errorf("%s: GoogleID = %q, want %q", c.name, got, c.want)
		}
	}
}
