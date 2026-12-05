package settings_test

import (
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

func TestKeywordMatch(t *testing.T) {
	tests := []struct {
		name, keyword, text string
		want                bool
	}{
		{"whole word", "intern", "Intern", true},
		{"not inside a longer word", "intern", "International Sales", false},
		{"not at the end of a word", "intern", "Sales Intern2", false},
		{"punctuation is a boundary", "intern", "Engineering (Intern)", true},
		{"several words, extra spaces", "engineering manager", "Senior Engineering  Manager", true},
		{"several words, wrong order", "engineering manager", "Manager of Engineering", false},
		{"case is ignored", "MANAGER", "engineering manager", true},
		{"accent in the text", "gerente", "Gérente de ventas", true},
		{"accent in the keyword", "gérente", "Gerente de ventas", true},
		{"n with tilde", "diseno", "Diseño gráfico", true},
		{"later occurrence matches", "dev", "Developer, Dev", true},
		{"keyword with punctuation inside a word", ".net", "ASP.NET Developer", true},
		{"keyword with symbols", "c++", "Senior C++ Engineer", true},
		{"c++ at the start", "c++", "C++ developer", true},
		{".net is not .network", ".net", "Senior .network engineer", false},
		{"c++ is not abc++", "c++", "abc++ developer", false},
		{"empty keyword never matches", "", "anything", false},
		{"blank keyword never matches", "   ", "anything", false},
		{"empty text never matches", "intern", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := settings.KeywordMatches(tt.keyword, tt.text); got != tt.want {
				t.Fatalf("KeywordMatches(%q, %q) = %v, want %v", tt.keyword, tt.text, got, tt.want)
			}
		})
	}
}
