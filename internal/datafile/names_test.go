package datafile

import (
	"strings"
	"testing"
)

// A field name after the entry number comes from the schema, but a name is
// still never printed longer than maxNameLen.
func TestEntryPrefix_CapsNameLength(t *testing.T) {
	long := strings.Repeat("n", maxNameLen+30)
	n, got := entryPrefix([]string{"2", "countries", long})
	want := "entry 3: countries." + strings.Repeat("n", maxNameLen) + "...: "
	if n != 3 || got != want {
		t.Errorf("entryPrefix = %d, %q, want 3, %q", n, got, want)
	}
	if n, got := entryPrefix([]string{"0", "lang"}); n != 1 || got != "entry 1: lang: " {
		t.Errorf("entryPrefix(short) = %d, %q", n, got)
	}
}
