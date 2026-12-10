package mcpserver

import (
	"os"
	"strings"
	"testing"

	"github.com/JorgeBoscan/techlatam/internal/profile"
)

// The profile prompt is kept once per language (profile_prompt_<part>.<locale>.txt): the server and the website both
// read those files. v0-37 adds es and pt, the seniority and period values, and the field keys.

// The English MCP text: what an `en` account gets from profile_from_cv.
const profileFromCVEnglish = "" +
	"Build the user's techlatam profile from the CV you already hold. Write a document in the " +
	"profile.v1 format with skills, languages, seniority (one of intern, junior, mid, senior, staff, principal, " +
	"lead), role_families and target_titles, plus the " +
	"preferences below, all in one document. Leave out every contact detail (name, email, phone, address, " +
	"links) and every " +
	"protected attribute (age, gender, nationality, marital status, photo, health, religion). " +
	"Fill in the preferences too, not only the CV: work_modes (remote, hybrid, onsite), employment_types " +
	"(employee, contractor), min_salary (amount, currency, period: month, year or hour) and exclude_keywords. " +
	"A CV rarely says these, so ask the user for each one the CV cannot tell you and never guess it. " +
	"Ask the user which country they live in (their country of residence) and put its two-letter code in " +
	"location.country; never infer it from an address, a phone prefix or a nationality. " +
	"The profile must include location.country and at least one entry in work_modes, target_titles, skills " +
	"and languages (each language with its level). " +
	"Then call the set_profile tool with that document. The CV itself never leaves this " +
	"conversation: do not send it anywhere, and do not paste it into any tool."

// What each language says for the exclusions that must never be lost: contact details and protected attributes.
var exclusionPhrases = map[string][]string{
	"en": {
		"Leave out every contact detail (name, email, phone, address, links)",
		"every protected attribute (age, gender, nationality, marital status, photo, health, religion)",
		"ask the user for each one", "which country they live in",
		"never infer it from an address, a phone prefix or a nationality",
	},
	"es": {
		"Deja fuera todos los datos de contacto (nombre, correo electrónico, teléfono, dirección, enlaces)",
		"todo atributo protegido (edad, género, nacionalidad, estado civil, foto, salud, religión)",
		"pregunta al usuario por cada dato", "en qué país vive",
		"nunca lo deduzcas de una dirección, de un prefijo telefónico ni de una nacionalidad",
	},
	"pt": {
		"Deixe de fora todos os dados de contato (nome, e-mail, telefone, endereço, links)",
		"todo atributo protegido (idade, gênero, nacionalidade, estado civil, foto, saúde, religião)",
		"pergunte ao usuário sobre cada item", "em que país ele mora",
		"nunca o deduza de um endereço, de um prefixo telefônico nem de uma nacionalidade",
	},
}

// The word for "tool" in each language: the paste ending names no tool.
var toolWords = map[string][]string{"en": {"tool"}, "es": {"herramienta"}, "pt": {"ferramenta"}}

// Words no language may translate: the profile.v1 keys, the enum and canonical values, the tool and format names.
var bodyTokens = []string{
	"profile.v1", "skills", "languages", "seniority", "role_families", "target_titles", "work_modes", "remote",
	"hybrid", "onsite", "employment_types", "employee", "contractor", "min_salary", "amount", "currency", "period",
	"month", "year", "hour", "exclude_keywords", "location.country", "techlatam",
	"intern", "junior", "mid", "senior", "staff", "principal", "lead",
}

func TestProfileFromCVText(t *testing.T) {
	if got := profilePromptFor("en"); got != profileFromCVEnglish {
		t.Fatalf("profile_from_cv text changed:\n got %q\nwant %q", got, profileFromCVEnglish)
	}
}

func readPromptPart(t *testing.T, part, locale string) string {
	t.Helper()

	data, err := os.ReadFile("profile_prompt_" + part + "." + locale + ".txt") //nolint:gosec // a fixed name here
	if err != nil {
		t.Fatalf("read the %s %s part: %v", locale, part, err)
	}

	return strings.TrimSpace(string(data))
}

// Every language has every part, non-empty, and the server serves body + MCP ending.
func TestProfilePromptHasEveryPartInEveryLanguage(t *testing.T) {
	for _, loc := range promptLocales {
		for _, part := range []string{"body", "mcp_end", "paste_end"} {
			if readPromptPart(t, part, loc) == "" {
				t.Errorf("%s %s part is empty", loc, part)
			}
		}

		want := readPromptPart(t, "body", loc) + " " + readPromptPart(t, "mcp_end", loc)
		if got := profilePromptFor(loc); got != want {
			t.Errorf("%s: the MCP prompt is not body + MCP ending:\n got %q\nwant %q", loc, got, want)
		}
	}
}

// FR-002/FR-003: every literal token is in every language's body; set_profile is in the MCP ending and the paste
// ending names no tool and asks for the JSON document.
func TestProfilePromptKeepsEveryLiteralToken(t *testing.T) {
	for _, loc := range promptLocales {
		body := readPromptPart(t, "body", loc)
		for _, tok := range bodyTokens {
			if !strings.Contains(body, tok) {
				t.Errorf("%s body lost the literal token %q", loc, tok)
			}
		}

		if mcpEnd := readPromptPart(t, "mcp_end", loc); !strings.Contains(mcpEnd, "set_profile") {
			t.Errorf("%s MCP ending does not name set_profile: %q", loc, mcpEnd)
		}

		paste := readPromptPart(t, "paste_end", loc)
		for _, tok := range []string{"JSON", "techlatam"} {
			if !strings.Contains(paste, tok) {
				t.Errorf("%s paste ending lost the literal token %q: %q", loc, tok, paste)
			}
		}

		for _, banned := range append([]string{"set_profile"}, toolWords[loc]...) {
			if strings.Contains(readPromptPart(t, "body", loc)+" "+paste, banned) {
				t.Errorf("%s paste prompt mentions %q", loc, banned)
			}
		}
	}
}

// FR-004: every field of the required set (x-required-profile) is named in every language's body. The set is read
// from profile.RequiredPointers, never copied here, so a field added to the schema fails this test until the prompt
// names it.
func TestProfilePromptNamesTheRequiredSetInEveryLanguage(t *testing.T) {
	if len(profile.RequiredPointers) == 0 {
		t.Fatal("the required set is empty")
	}

	for _, loc := range promptLocales {
		body := readPromptPart(t, "body", loc)
		for _, ptr := range profile.RequiredPointers {
			key := strings.ReplaceAll(strings.TrimPrefix(ptr, "/"), "/", ".")
			if !strings.Contains(body, key) {
				t.Errorf("%s body does not name the required field %q", loc, key)
			}
		}
	}
}

// The exclusions and the never-guess rules keep their meaning in every language.
func TestProfilePromptBodyKeepsItsRulesInEveryLanguage(t *testing.T) {
	for _, loc := range promptLocales {
		body := readPromptPart(t, "body", loc)
		for _, want := range exclusionPhrases[loc] {
			if !strings.Contains(body, want) {
				t.Errorf("%s body lost %q", loc, want)
			}
		}
	}
}

// An unknown locale gets English.
func TestProfilePromptForFallsBackToEnglish(t *testing.T) {
	for _, loc := range []string{"", "xx", "fr", "ES"} {
		if got := profilePromptFor(loc); got != profilePromptFor("en") {
			t.Errorf("profilePromptFor(%q) is not English", loc)
		}
	}

	if profilePromptFor("es") == profilePromptFor("en") || profilePromptFor("pt") == profilePromptFor("es") {
		t.Error("the languages are not distinct")
	}
}
