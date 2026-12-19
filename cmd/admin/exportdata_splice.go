package main

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// edit is one change to a file's original bytes, so a file the export touches keeps its own indentation, blank lines,
// comments and flow-map spacing everywhere but the lines that carry the change.
type edit struct {
	line int    // the 1-based line of the original: the line to change, or the line to insert after
	col  int    // a replacement's 1-based column (as yaml.v3 counts it); 0 for an insertion
	old  string // a replacement: the token the original must hold at line:col
	text string // the new token, or the lines to insert
	rank int    // insertions after one line: the lower rank comes first (an entry's own key before an appended item)
	what string // the entry the edit belongs to, for messages
}

// splice applies edits to body. A replacement is refused unless the bytes at its position are the token it expects, so
// a wrong position can never rewrite something else. Edits run bottom-up, so the line numbers of the rest stay valid;
// insertions at the same line come in order of rank, then in the order they were recorded in.
func splice(body []byte, edits []edit) ([]byte, error) {
	if bytes.Contains(body, []byte("\r")) {
		return nil, errors.New(
			"the file has CRLF line endings, so its lines cannot be edited in place: edit it by hand",
		)
	}

	lines := strings.SplitAfter(string(body), "\n")

	edits = slices.Clone(edits)
	slices.Reverse(edits)
	slices.SortStableFunc(edits, func(a, b edit) int {
		if a.line != b.line {
			return b.line - a.line
		}

		if a.col != b.col {
			return b.col - a.col
		}

		return b.rank - a.rank
	})

	for _, ed := range edits {
		if ed.line < 1 || ed.line > len(lines) {
			return nil, fmt.Errorf("line %d is not in the file", ed.line)
		}

		if ed.col == 0 {
			lines = insertAfter(lines, ed)
			continue
		}

		l, err := replaceAt(lines[ed.line-1], ed)
		if err != nil {
			return nil, err
		}

		lines[ed.line-1] = l
	}

	return []byte(strings.Join(lines, "")), nil
}

// replaceAt replaces the token ed.old at ed.col of line, or fails when the line does not hold it there.
func replaceAt(line string, ed edit) (string, error) {
	off := byteOffset(line, ed.col)
	if off < 0 || !strings.HasPrefix(line[off:], ed.old) {
		return "", fmt.Errorf("line %d does not hold %q at column %d", ed.line, ed.old, ed.col)
	}

	return line[:off] + ed.text + line[off+len(ed.old):], nil
}

// byteOffset is the byte index of the 1-based rune column col in line, or -1 when the line is shorter.
func byteOffset(line string, col int) int {
	n := 0

	for i := range line {
		if n == col-1 {
			return i
		}

		n++
	}

	if n == col-1 {
		return len(line)
	}

	return -1
}

// insertAfter puts ed.text (whole lines) after the line ed.line. When that line is the last one and has no newline, the
// file still ends without one.
func insertAfter(lines []string, ed edit) []string {
	text := ed.text
	if prev := lines[ed.line-1]; !strings.HasSuffix(prev, "\n") {
		lines[ed.line-1] = prev + "\n"
		text = strings.TrimSuffix(text, "\n")
	}

	return slices.Insert(lines, ed.line, text)
}

// lastLine is the last line a node, with everything under it, starts on.
func lastLine(n *yaml.Node) int {
	last := n.Line
	for _, c := range n.Content {
		last = max(last, lastLine(c))
	}

	return last
}

// nextStart is the first line after line that any node of n starts on; none is len(lines)+1, past the end of the file.
func nextStart(n *yaml.Node, line, none int) int {
	if n.Line > line {
		none = min(none, n.Line)
	}

	for _, c := range n.Content {
		none = nextStart(c, line, none)
	}

	return none
}

// endLine is the last line of m's content in a file with these lines (each ending in its newline): the line before the
// next node starts, less the blank and comment lines that follow m, so a block scalar, a multi-line plain scalar or a
// flow list that ends m is passed to its end. A node starts no later than it ends, so never earlier than lastLine(m).
func endLine(lines []string, doc, m *yaml.Node) int {
	last, total := lastLine(m), len(lines)
	if lines[total-1] == "" {
		total--
	}

	end := nextStart(doc, last, total+1) - 1
	for end > last && isBlankOrComment(lines[end-1]) {
		end--
	}

	return end
}

func isBlankOrComment(line string) bool {
	t := strings.TrimSpace(line)

	return t == "" || strings.HasPrefix(t, "#")
}

// sameDocument checks that two bodies parse to the same data: the spliced file against the one the node tree describes.
func sameDocument(spliced, expected []byte) error {
	var got, want any
	if err := yaml.Unmarshal(spliced, &got); err != nil {
		return fmt.Errorf("the edited file is not valid YAML: %w", err)
	}

	if err := yaml.Unmarshal(expected, &want); err != nil {
		return err
	}

	if !reflect.DeepEqual(got, want) {
		return errors.New("the edited file does not parse to what the change describes: change it by hand")
	}

	return nil
}
