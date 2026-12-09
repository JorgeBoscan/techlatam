package mcpserver

import (
	"os"
	"strings"
	"testing"
)

// The profile_from_cv text the MCP server served before v0-29 split it into a shared body and two endings: the
// split must not change a byte of it.
const profileFromCVBefore = "" +
	"Build the user's techlatam profile from the CV you already hold. Write a document in the " +
	"profile.v1 format with skills, languages, seniority, role families, target titles and work " +
	"preferences. Leave out every contact detail (name, email, phone, address, links) and every " +
	"protected attribute (age, gender, nationality, marital status, photo, health, religion). " +
	"Then call the set_profile tool with that document. The CV itself never leaves this " +
	"conversation: do not send it anywhere, and do not paste it into any tool."

func TestProfileFromCVTextIsUnchanged(t *testing.T) {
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
