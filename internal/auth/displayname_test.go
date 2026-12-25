package auth

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanDisplayName(t *testing.T) {
	long := strings.Repeat("ab ", 50) // 150 runes; the cut at 100 lands after a space

	tests := []struct{ name, in, want string }{
		{"plain", "Ana Pérez", "Ana Pérez"},
		{"edges", "  Ana Pérez \t", "Ana Pérez"},
		{"inner runs", "Ana   \t  Pérez", "Ana Pérez"},
		{"newline", "Ana\nPérez\r\n", "Ana Pérez"},
		{"right-to-left override", "\u202eevil", "evil"},
		{"bidi isolate", "A\u2066b\u2069c", "Abc"},
		{"zero width", "A\u200bna", "Ana"},
		{"bom", "\ufeffAna", "Ana"},
		{"control", "A\x00n\x07a\u0085", "Ana"},
		{"invalid utf8", "An\xff\xfea", "Ana"},
		{"no-break and ideographic space", "Ana\u00a0\u3000Pérez", "Ana Pérez"},
		{"only blanks", " \t\u200b\u202e \n", ""},
		{"empty", "", ""},
		{"arabic", "محمد علي", "محمد علي"},
		{"cjk", "山田太郎", "山田太郎"},
		// ZWJ (U+200D) is a format character and is removed with the rest, so a joined emoji becomes its parts.
		{"emoji", "Ana 👩🏽\u200d💻", "Ana 👩🏽💻"},
		{"emoji flag", "Ana 🇨🇴", "Ana 🇨🇴"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CleanDisplayName(tc.in); got != tc.want {
				t.Fatalf("CleanDisplayName(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}

	t.Run("cut to 100 runes, no trailing space", func(t *testing.T) {
		got := CleanDisplayName(long)
		if n := utf8.RuneCountInString(got); n > 100 || n < 99 || strings.HasSuffix(got, " ") {
			t.Fatalf("got %d runes %q", n, got)
		}
	})

	t.Run("cut counts runes, not bytes", func(t *testing.T) {
		got := CleanDisplayName(strings.Repeat("é", 150))
		if utf8.RuneCountInString(got) != 100 || !utf8.ValidString(got) {
			t.Fatalf("got %d runes", utf8.RuneCountInString(got))
		}
	})
}
