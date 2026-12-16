// Package totp is RFC 6238 time-based one-time codes (HMAC-SHA1, 6 digits, 30 s steps) on the standard library, and
// the AES-256-GCM seal the secret is stored under. Every authenticator app supports these defaults.
package totp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 default, what every authenticator app supports; not for collisions
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

const (
	stepSeconds = 30
	digits      = 6
	secretBytes = 20 // the 160-bit HMAC-SHA1 block RFC 4226 recommends
	// Window is how many steps either side of the server's current one a code is accepted for (clock drift).
	Window = 1
	// KeyBytes is the AES-256 key length Seal and Open need.
	KeyBytes = 32
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// ErrOpen means a sealed secret did not open: wrong key, another user's row, or damaged data.
var ErrOpen = errors.New("totp: sealed secret does not open")

// NewSecret returns a fresh random secret.
func NewSecret() ([]byte, error) {
	s := make([]byte, secretBytes)
	if _, err := rand.Read(s); err != nil {
		return nil, fmt.Errorf("totp: generate secret: %w", err)
	}

	return s, nil
}

// Encode is the secret as authenticator apps take it: base32 without padding.
func Encode(secret []byte) string { return b32.EncodeToString(secret) }

// Decode reverses Encode.
func Decode(s string) ([]byte, error) { return b32.DecodeString(s) }

// URI is the otpauth address a QR code carries.
func URI(issuer, account string, secret []byte) string {
	q := url.Values{
		"secret": {Encode(secret)}, "issuer": {issuer}, "algorithm": {"SHA1"},
		"digits": {strconv.Itoa(digits)}, "period": {strconv.Itoa(stepSeconds)},
	}

	return "otpauth://totp/" + url.PathEscape(issuer) + ":" + url.PathEscape(account) + "?" + q.Encode()
}

// Step is the time step a moment falls in.
func Step(t time.Time) int64 { return t.Unix() / stepSeconds }

// At is the 6-digit code for a step.
func At(secret []byte, step int64) string { return code(secret, step, digits) }

// code is RFC 4226 HOTP with the counter set to the step. n is a parameter so the test can check the RFC's own
// 8-digit vectors; the package exposes 6.
func code(secret []byte, step int64, n int) string {
	mac := hmac.New(sha1.New, secret)

	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step)) //nolint:gosec // steps are positive Unix-time quotients

	mac.Write(counter[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff

	mod := uint32(1)
	for range n {
		mod *= 10
	}

	return fmt.Sprintf("%0*d", n, bin%mod)
}

// Check says whether submitted is the code for a step within Window of now, and which step it was. It compares every
// step in constant time and never stops at the first hit.
func Check(secret []byte, submitted string, now time.Time) (step int64, ok bool) {
	if len(submitted) != digits {
		return 0, false
	}

	current := Step(now)

	for s := current - Window; s <= current+Window; s++ {
		if subtle.ConstantTimeCompare([]byte(submitted), []byte(At(secret, s))) == 1 {
			step, ok = s, true
		}
	}

	return step, ok
}

// Seal encrypts a secret under key, bound to userID (associated data): the same bytes copied to another user's row do
// not open. The random 12-byte nonce comes first in the result.
func Seal(key []byte, userID string, plaintext []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("totp: nonce: %w", err)
	}

	return gcm.Seal(nonce, nonce, plaintext, []byte(userID)), nil
}

// Open reverses Seal. Any failure is ErrOpen: the cause is never worth telling the caller.
func Open(key []byte, userID string, sealed []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	if len(sealed) < gcm.NonceSize()+gcm.Overhead() {
		return nil, ErrOpen
	}

	nonce, body := sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():]

	plain, err := gcm.Open(nil, nonce, body, []byte(userID))
	if err != nil {
		return nil, ErrOpen
	}

	return plain, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeyBytes {
		return nil, fmt.Errorf("totp: the key must be %d bytes", KeyBytes)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("totp: cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("totp: gcm: %w", err)
	}

	return gcm, nil
}
