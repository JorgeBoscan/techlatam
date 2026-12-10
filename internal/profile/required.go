package profile

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/JorgeBoscan/techlatam/schemas"
)

// The three ways a profile is written. The preferences route writes none and leaves the stored one.
const (
	SourceForm  Source = "form"
	SourcePaste Source = "paste"
	SourceMCP   Source = "mcp"
)

// RequiredPointers is the required profile set: JSON pointers into profile.v1, read from the
// "x-required-profile" keyword of schemas/mcp/set_profile.input.json, the one place the list is written.
var RequiredPointers = loadRequired()

// workModeSeparators are the characters CanonicalWorkMode ignores: "on site", "on-site" and "on_site" are one value.
var workModeSeparators = strings.NewReplacer(" ", "", "-", "", "_", "")

// canonicalWorkModes are the values jobs and matching use. work_modes stays free text: any other value passes through.
var canonicalWorkModes = []string{"remote", "hybrid", "onsite"}

// Source says how the stored profile was last written (profiles.source).
type Source string

func loadRequired() []string {
	raw, err := schemas.FS.ReadFile("mcp/set_profile.input.json")
	if err != nil {
		panic("profile: embedded set_profile schema: " + err.Error()) // unreachable: it is embedded
	}

	var doc struct {
		Required []string `json:"x-required-profile"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil || len(doc.Required) == 0 {
		panic(fmt.Sprintf("profile: x-required-profile of set_profile is unreadable or empty (%v)", err))
	}

	return doc.Required
}

// Missing returns the required pointers the document does not hold, in declared order. Empty means complete.
// A string counts as present when it is not empty, a list when it has at least one item. It names fields only.
func Missing(doc Document) []string {
	var tree any
	if err := json.Unmarshal(mustJSON(doc), &tree); err != nil {
		panic("profile: re-read of a marshalled document: " + err.Error()) // unreachable
	}

	var out []string

	for _, p := range RequiredPointers {
		if !present(tree, p) {
			out = append(out, p)
		}
	}

	return out
}

// present walks the pointer through the decoded document.
func present(node any, pointer string) bool {
	for _, key := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
		obj, ok := node.(map[string]any)
		if !ok {
			return false
		}

		if node, ok = obj[key]; !ok {
			return false
		}
	}

	switch v := node.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	default:
		return true
	}
}

// Complete says whether a stored row (its two JSON columns) holds the whole required set.
func Complete(cvRaw, prefsRaw []byte) bool {
	var doc Document
	if json.Unmarshal(cvRaw, &doc.CV) != nil || json.Unmarshal(prefsRaw, &doc.Prefs) != nil {
		return false
	}

	return len(Missing(doc)) == 0
}

// CanonicalWorkMode lowercases a work mode and ignores spaces, hyphens and underscores, so "On Site", "on-site",
// "on_site" and "ONSITE" are all "onsite" (and likewise remote and hybrid), the form jobs carry. Any other value
// comes back trimmed and lowercased only. It is the one place the rule lives; every profile write applies it.
func CanonicalWorkMode(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if compact := workModeSeparators.Replace(s); slices.Contains(canonicalWorkModes, compact) {
		return compact
	}

	return s
}

// canonicalizeWorkModes maps every entry, drops empty ones and repeats, and keeps the order. nil stays nil.
func canonicalizeWorkModes(modes []string) []string {
	if modes == nil {
		return nil
	}

	out := make([]string, 0, len(modes))

	for _, m := range modes {
		if c := CanonicalWorkMode(m); c != "" && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}

	return out
}
