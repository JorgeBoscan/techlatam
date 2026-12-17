// Package subjectkey makes the keyed one-way hash of a person's Google id. One scheme, one key: it counts a person's
// monthly AI runs across account deletion (ai_usage) and finds their consent receipts again after deletion
// (consent_receipts). The raw Google id is never stored or logged.
package subjectkey

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"regexp"

	"github.com/JorgeBoscan/techlatam/internal/auth"
)

const (
	prefix        = "google:"
	fingerprintID = "techlatam-subject-key-id"
	// fingerprintBytes is how many bytes of the fingerprint's HMAC are kept (16 hex characters).
	fingerprintBytes = 8
)

var googleUserName = regexp.MustCompile(`^Google_(.+)$`)

// Key is HMAC-SHA256(secret, "google:" + the person's Google id). Changing these bytes orphans every stored key.
func Key(secret, googleID string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(prefix + googleID))

	return mac.Sum(nil)
}

// Fingerprint names the secret that made a Key without revealing it: the first 8 bytes, hex, of
// HMAC-SHA256(secret, "techlatam-subject-key-id"). A receipt stores it so the right (rotated) secret can be found.
func Fingerprint(secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fingerprintID))

	return hex.EncodeToString(mac.Sum(nil)[:fingerprintBytes])
}

// GoogleID is the person's provider id: the verified sign-in token's ExternalID, else the `Google_<id>` user name; ""
// when neither gives one (a dev account).
func GoogleID(id auth.Identity, username string) string {
	if id.Method == auth.MethodSession && id.ExternalID != "" {
		return id.ExternalID
	}

	if m := googleUserName.FindStringSubmatch(username); m != nil {
		return m[1]
	}

	return ""
}
