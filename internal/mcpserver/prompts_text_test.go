package mcpserver

import (
	"os"
	"strings"
	"testing"
)

// The profile_from_cv text the MCP server serves: the shared body (v0-36 added the preferences, the country and the
// required set to it) and the MCP ending. Every exclusion of the original text stays.
const profileFromCVBefore = "" +
	"Build the user's techlatam profile from the CV you already hold. Write a document in the " +
	"profile.v1 format with skills, languages, seniority, role families and target titles, plus the " +
	"preferences below, all in one document. Leave out every contact detail (name, email, phone, address, " +
	"links) and every " +
	"protected attribute (age, gender, nationality, marital status, photo, health, religion). " +
	"Fill in the preferences too, not only the CV: work_modes (remote, hybrid, onsite), employment_types " +
	"(employee, contractor), min_salary (amount, currency, period) and exclude_keywords. A CV rarely says " +
	"these, so ask the user for each one the CV cannot tell you and never guess it. " +
	"Ask the user which country they live in (their country of residence) and put its two-letter code in " +
	"location.country; never infer it from an address, a phone prefix or a nationality. " +
	"The profile must include location.country and at least one work mode, target title, skill and language " +
	"with its level. " +
	"Then call the set_profile tool with that document. The CV itself never leaves this " +
	"conversation: do not send it anywhere, and do not paste it into any tool."

func TestProfileFromCVText(t *testing.T) {
	if profileFromCVText != profileFromCVBefore {
		t.Fatalf("profile_from_cv text changed:\n got %q\nwant %q", profileFromCVText, profileFromCVBefore)
	}
}

// The website's paste box shows the same body with the paste ending (web/scripts/write-mcp-prompt.ts): it is pasted
// into a plain AI chat, so it names no tool and asks for the JSON document only.
func TestPastePromptNamesNoToolAndAsksForJSONOnly(t *testing.T) {
	body := readPromptPart(t, "profile_prompt_body.txt")
	paste := body + " " + readPromptPart(t, "profile_prompt_paste_end.txt")
	if !strings.HasPrefix(profileFromCVText, body+" ") {
		t.Fatalf("the MCP prompt does not start with the shared body")
	}
	for _, banned := range []string{"set_profile", "tool"} {
		if strings.Contains(paste, banned) {
			t.Errorf("paste prompt mentions %q: %q", banned, paste)
		}
	}
	if !strings.Contains(paste, "Reply with only that JSON document") {
		t.Errorf("paste prompt does not ask for the JSON document only: %q", paste)
	}
}

func readPromptPart(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name) //nolint:gosec // a fixed file name in this package, never input
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return strings.TrimSpace(string(data))
}

// v0-36: the shared body asks for the preferences and the country of residence, never infers the country, states the
// required set, and keeps every exclusion; the body names no tool, because the website's paste box shows it too.
func TestProfilePromptBodyAsksForPreferencesAndCountry(t *testing.T) {
	body := readPromptPart(t, "profile_prompt_body.txt")

	for _, want := range []string{
		"work_modes", "employment_types", "min_salary", "exclude_keywords", "ask the user for each one",
		"which country they live in", "never infer it from an address, a phone prefix or a nationality",
		"must include location.country and at least one work mode, target title, skill and language with its level",
		"Leave out every contact detail (name, email, phone, address, links)",
		"every protected attribute (age, gender, nationality, marital status, photo, health, religion)",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the prompt body lost %q", want)
		}
	}
}
