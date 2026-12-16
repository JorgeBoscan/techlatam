package totp

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// RFC 6238 appendix B, SHA-1: secret "12345678901234567890", 8-digit codes at these Unix times.
var rfcVectors = []struct {
	unix int64
	code string
}{
	{59, "94287082"},
	{1111111109, "07081804"},
	{1111111111, "14050471"},
	{1234567890, "89005924"},
	{2000000000, "69279037"},
	{20000000000, "65353130"},
}

var rfcSecret = []byte("12345678901234567890")

func TestCode_MatchesTheRFC6238Vectors(t *testing.T) {
	for _, v := range rfcVectors {
		if got := code(rfcSecret, v.unix/stepSeconds, 8); got != v.code {
			t.Errorf("t=%d: got %s, want %s", v.unix, got, v.code)
		}
		// The exposed 6-digit code is the last six digits of the same value.
		if got, want := At(rfcSecret, v.unix/stepSeconds), v.code[2:]; got != want {
			t.Errorf("t=%d: At = %s, want %s", v.unix, got, want)
		}
	}
}

func TestCheck_AcceptsOneStepEitherSideAndNoMore(t *testing.T) {
	now := time.Unix(1111111109, 0)
	step := now.Unix() / stepSeconds

	for _, tc := range []struct {
		name string
		step int64
		ok   bool
	}{
		{"previous", step - 1, true},
		{"current", step, true},
		{"next", step + 1, true},
		{"two back", step - 2, false},
		{"two ahead", step + 2, false},
	} {
		got, ok := Check(rfcSecret, At(rfcSecret, tc.step), now)
		if ok != tc.ok {
			t.Errorf("%s: ok = %v, want %v", tc.name, ok, tc.ok)
		}

		if ok && got != tc.step {
			t.Errorf("%s: step = %d, want %d", tc.name, got, tc.step)
		}
	}
}

func TestCheck_RefusesMalformedCodes(t *testing.T) {
	now := time.Unix(1111111109, 0)
	good := At(rfcSecret, now.Unix()/stepSeconds)

	for _, c := range []string{"", "12345", good + "0", "abcdef", " " + good[1:], strings.Repeat("0", 6)[:5]} {
		if _, ok := Check(rfcSecret, c, now); ok && c != good {
			t.Errorf("Check accepted %q", c)
		}
	}
}

func TestNewSecretAndEncoding(t *testing.T) {
	a, err := NewSecret()
	if err != nil || len(a) != 20 {
		t.Fatalf("NewSecret = %d bytes, %v", len(a), err)
	}

	b, _ := NewSecret()
	if bytes.Equal(a, b) {
		t.Fatal("two secrets are equal")
	}

	enc := Encode(rfcSecret)
	if enc != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" || strings.Contains(enc, "=") {
		t.Errorf("Encode = %q", enc)
	}

	back, err := Decode(enc)
	if err != nil || !bytes.Equal(back, rfcSecret) {
		t.Errorf("Decode round trip failed: %v", err)
	}
}

func TestURI(t *testing.T) {
	got := URI("TechLatam", "admin@example.test", rfcSecret)
	want := "otpauth://totp/TechLatam:admin@example.test?algorithm=SHA1&digits=6&issuer=TechLatam&" +
		"period=30&secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

	if got != want {
		t.Errorf("URI =\n %s\nwant\n %s", got, want)
	}
}

func TestSealOpen(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	sealed, err := Seal(key, "user-1", rfcSecret)
	if err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(sealed, rfcSecret) {
		t.Fatal("the sealed value holds the plaintext")
	}

	if got, err := Open(key, "user-1", sealed); err != nil || !bytes.Equal(got, rfcSecret) {
		t.Fatalf("Open = %q, %v", got, err)
	}

	if _, err := Open(key, "user-2", sealed); err == nil {
		t.Error("Open accepted another user id")
	}

	if _, err := Open(bytes.Repeat([]byte{8}, 32), "user-1", sealed); err == nil {
		t.Error("Open accepted another key")
	}

	if _, err := Open(key, "user-1", sealed[:5]); err == nil {
		t.Error("Open accepted a truncated value")
	}

	again, _ := Seal(key, "user-1", rfcSecret)
	if bytes.Equal(sealed, again) {
		t.Error("two seals of one value are equal: the nonce is not random")
	}

	if _, err := Seal([]byte("short"), "user-1", rfcSecret); err == nil {
		t.Error("Seal accepted a short key")
	}
}
