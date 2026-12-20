package main

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/companiesadmin"
)

const (
	companiesGlob = "settings/companies/*.yaml"
	addedFile     = "settings/companies/admin-added.yaml"
	sitesFolder   = "settings/sites/"
	addedHeader   = "Companies added from the admin Companies page (admin export-data). Move them to the file you\n" +
		"prefer; the data repo is the source of record."
)

// editor applies an export to an in-memory copy of a data repo checkout. The YAML is parsed as nodes to find each
// target and to say what the result must hold; the new bodies are the original bytes with only the lines that carry a
// change spliced (exportdata_splice.go), so indentation, blank lines, comments and flow-map spacing stay as written.
type editor struct {
	files fstest.MapFS
	nodes map[string]*yaml.Node // the parsed document of every file looked at, by path; it holds the changes too
	dirty map[string]bool       // the paths whose document changed
	edits map[string][]edit     // the changes to each dirty path's original bytes
	fresh map[string]bool       // the dirty paths with no items to splice after: written whole from nodes
}

func newEditor(files fstest.MapFS) *editor {
	return &editor{
		files: files, nodes: map[string]*yaml.Node{}, dirty: map[string]bool{},
		edits: map[string][]edit{}, fresh: map[string]bool{},
	}
}

// apply makes every change of f.
func (e *editor) apply(f companiesadmin.File) error {
	for _, c := range f.Companies {
		if err := e.company(c); err != nil {
			return err
		}
	}

	for _, s := range f.Sources {
		if err := e.source(s); err != nil {
			return err
		}
	}

	return nil
}

// company sets enabled on the entry that holds the target, or appends an add. An enable of a target the checkout does
// not have, and that carries no name to add it by, is refused with its name; a disable of one is already settled.
func (e *editor) company(c companiesadmin.FileCompany) error {
	entry, path, err := e.find(c.Site, c.ID)
	if err != nil {
		return err
	}

	target := c.Site + "/" + c.ID

	switch {
	case entry != nil:
		if n := matchCount(entry); n > 1 {
			return fmt.Errorf("%s is one of %d matches of a company in %s: change its enabled by hand", target, n, path)
		}

		return e.setEnabled(path, entry, c.Enabled)
	case !c.Enabled:
		say(stdout, "skipped %s: not in the checkout, so already off", target)
	case c.Name == "":
		return fmt.Errorf("%s is not in the checkout and the export gives no name to add it by", target)
	default:
		return e.appendAdded(c)
	}

	return nil
}

// source sets enabled on a site's file.
func (e *editor) source(s companiesadmin.FileSource) error {
	path := sitesFolder + s.Site + ".yaml"

	doc, err := e.doc(path)
	if err != nil {
		return err
	}

	if doc == nil || doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("%s is not in the checkout as a site file", path)
	}

	return e.setEnabled(path, doc.Content[0], s.Enabled)
}

// doc is the parsed document of a file of the checkout; nil when the checkout has no such file.
func (e *editor) doc(path string) (*yaml.Node, error) {
	if n, ok := e.nodes[path]; ok {
		return n, nil
	}

	body, err := fs.ReadFile(e.files, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil //nolint:nilnil // a missing file is an answer: the caller decides
	}

	if err != nil {
		return nil, err
	}

	var n yaml.Node
	if err = yaml.Unmarshal(body, &n); err != nil {
		return nil, fmt.Errorf("%s is not valid YAML: %w", path, err)
	}

	e.nodes[path] = &n

	return &n, nil
}

// find is the company entry (a mapping node) of the checkout that has a match for the target, and its file.
func (e *editor) find(site, id string) (*yaml.Node, string, error) {
	paths, _ := fs.Glob(e.files, companiesGlob)
	slices.Sort(paths)

	for _, p := range paths {
		doc, err := e.doc(p)
		if err != nil {
			return nil, "", err
		}

		for _, entry := range entries(doc) {
			if hasMatch(entry, site, id) {
				return entry, p, nil
			}
		}
	}

	return nil, "", nil
}

// appendAdded adds the company to admin-added.yaml: after the last item of the file, at its item indentation; a file
// that is missing or has no items is written whole, with a header comment.
func (e *editor) appendAdded(c companiesadmin.FileCompany) error {
	doc, err := e.doc(addedFile)
	if err != nil {
		return err
	}

	if doc == nil || doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		doc = &yaml.Node{
			Kind: yaml.DocumentNode, HeadComment: addedHeader,
			Content: []*yaml.Node{{Kind: yaml.SequenceNode}},
		}
		e.nodes[addedFile] = doc
	}

	seq, entry := doc.Content[0], newEntry(c)
	if seq.Kind != yaml.SequenceNode {
		return fmt.Errorf("%s is not a list of companies", addedFile)
	}

	e.dirty[addedFile] = true

	if e.fresh[addedFile] || len(seq.Content) == 0 {
		e.fresh[addedFile] = true
		seq.Content = append(seq.Content, entry)

		return nil
	}

	item, err := e.renderItem(seq, entry)
	if err != nil {
		return err
	}

	e.edits[addedFile] = append(
		e.edits[addedFile],
		edit{line: e.endLine(addedFile, seq), text: item, rank: 1, what: strconv.Quote(c.Name)},
	)
	seq.Content = append(seq.Content, entry)

	return nil
}

// renderItem is the entry as a list item of the added file: the dash in the column of the existing items' dash, and
// the keys the same distance from it.
func (e *editor) renderItem(seq, entry *yaml.Node) (string, error) {
	first := seq.Content[0]
	body, _ := fs.ReadFile(e.files, addedFile)

	lines := strings.Split(string(body), "\n")
	if seq.Style&yaml.FlowStyle != 0 || first.Line < 1 || first.Line > len(lines) {
		return "", fmt.Errorf("%s is not a block list of companies: add the company by hand", addedFile)
	}

	off := byteOffset(lines[first.Line-1], first.Column)
	if off < 0 || !strings.HasSuffix(strings.TrimRight(lines[first.Line-1][:off], " "), "-") {
		return "", fmt.Errorf(
			"%s: the first item does not start with a dash on its line: add the company by hand",
			addedFile,
		)
	}

	dash := utf8.RuneCountInString(strings.TrimRight(lines[first.Line-1][:off], " ")) - 1

	rel := first.Column - 1 - dash
	if rel < 2 {
		return "", fmt.Errorf(
			"%s: the first item's layout is not one this edit can follow: add the company by hand",
			addedFile,
		)
	}

	// The encoder cannot put keys more than two columns after a dash, so the entry is encoded as a mapping and laid
	// out here: the dash on its first line, every other line the same distance in.
	item, err := encodeItem(entry, lines, first)
	if err != nil {
		return "", err
	}

	pad, keys := strings.Repeat(" ", dash), strings.Repeat(" ", rel)
	out := strings.Split(strings.TrimSuffix(string(item), "\n"), "\n")

	for i, l := range out {
		out[i] = pad + keys + l
		if i == 0 {
			out[i] = pad + "-" + keys[1:] + l
		}
	}

	return strings.Join(out, "\n") + "\n", nil
}

// encodeItem is the entry as a mapping, its match written with the flow-map spacing of the file's first item.
func encodeItem(entry *yaml.Node, lines []string, first *yaml.Node) ([]byte, error) {
	item, err := encodeYAML(entry, 2)
	if err != nil {
		return nil, err
	}

	if flowSpacing(lines, first) {
		item = spaceMatch(item)
	}

	return item, nil
}

// flowSpacing says whether the file writes its first item's match as a flow map with a space inside the brace
// (`match: [{ site: x }]`), so an appended match can be written the same way.
func flowSpacing(lines []string, first *yaml.Node) bool {
	m := value(first, "match")
	if m == nil || m.Kind != yaml.SequenceNode || len(m.Content) == 0 {
		return false
	}

	fm := m.Content[0]
	if fm.Kind != yaml.MappingNode || fm.Style&yaml.FlowStyle == 0 || fm.Line < 1 || fm.Line > len(lines) {
		return false
	}

	off := byteOffset(lines[fm.Line-1], fm.Column)

	return off >= 0 && strings.HasPrefix(lines[fm.Line-1][off:], "{ ")
}

// spaceMatch writes the flow map of the encoded entry's `match:` line with a space inside its braces. It changes only
// the opening `[{` and the closing `}]` of that line, so a brace inside a quoted value is left alone.
func spaceMatch(item []byte) []byte {
	lines := strings.Split(string(item), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "match: [{") && strings.HasSuffix(l, "}]") {
			lines[i] = "match: [{ " + strings.TrimSuffix(strings.TrimPrefix(l, "match: [{"), "}]") + " }]"
		}
	}

	return []byte(strings.Join(lines, "\n"))
}

// encode is the new body of every file that changed.
func (e *editor) encode() (map[string][]byte, error) {
	out := map[string][]byte{}

	for p := range e.dirty {
		body, err := e.body(p)
		if err != nil {
			return nil, fmt.Errorf("writing %s: %w", p, err)
		}

		out[p] = body
	}

	return out, nil
}

// body is the new body of one changed file. A spliced body must parse to what the nodes now describe, or nothing is
// written.
func (e *editor) body(p string) ([]byte, error) {
	whole, err := encodeYAML(e.nodes[p], 2)
	if err != nil || e.fresh[p] {
		return whole, err
	}

	orig, err := fs.ReadFile(e.files, p)
	if err != nil {
		return nil, err
	}

	spliced, err := splice(orig, e.edits[p])
	if err == nil {
		err = sameDocument(spliced, whole)
	}

	if err != nil {
		return nil, fmt.Errorf("the change to %s: %w", changed(e.edits[p]), err)
	}

	return spliced, nil
}

// changed names the entries a file's edits belong to, for a message.
func changed(edits []edit) string {
	var names []string

	for _, ed := range edits {
		if !slices.Contains(names, ed.what) {
			names = append(names, ed.what)
		}
	}

	return strings.Join(names, ", ")
}

// endLine is the last line of the content of m, a node of path.
func (e *editor) endLine(path string, m *yaml.Node) int {
	body, _ := fs.ReadFile(e.files, path)

	return endLine(strings.SplitAfter(string(body), "\n"), e.nodes[path], m)
}

// entries are the company entries of a parsed companies file (none for an empty file).
func entries(doc *yaml.Node) []*yaml.Node {
	if doc == nil || doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 ||
		doc.Content[0].Kind != yaml.SequenceNode {
		return nil
	}

	return doc.Content[0].Content
}

// value is the value node of key in a mapping node, or nil.
func value(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}

	return nil
}

// matchCount is how many sites a company entry matches.
func matchCount(entry *yaml.Node) int {
	if m := value(entry, "match"); m != nil {
		return len(m.Content)
	}

	return 0
}

// hasMatch says whether the entry has a match for site and id.
func hasMatch(entry *yaml.Node, site, id string) bool {
	m := value(entry, "match")
	if m == nil {
		return false
	}

	return slices.ContainsFunc(m.Content, func(item *yaml.Node) bool {
		s, i := value(item, "site"), value(item, "id")

		return s != nil && i != nil && s.Value == site && i.Value == id
	})
}

// setEnabled sets or replaces the enabled key of a mapping node of path, and records the one-line edit. It is always
// written explicitly, true included.
func (e *editor) setEnabled(path string, m *yaml.Node, on bool) error {
	val := strconv.FormatBool(on)
	v := value(m, "enabled")

	switch {
	case v != nil && (v.Kind != yaml.ScalarNode || v.Style != 0 || v.Tag == "!!null"):
		return fmt.Errorf("%s: %s has an enabled that is not a plain true or false: change it by hand", path, label(m))
	case v != nil:
		e.edits[path] = append(
			e.edits[path],
			edit{line: v.Line, col: v.Column, old: v.Value, text: val, what: label(m)},
		)
		v.Tag, v.Value = "!!bool", val
	case m.Style&yaml.FlowStyle != 0 || len(m.Content) == 0:
		return fmt.Errorf(
			"%s: %s is written as a flow map, so enabled cannot be added in place: add it by hand",
			path,
			label(m),
		)
	default:
		e.edits[path] = append(e.edits[path], edit{
			line: e.endLine(path, m), what: label(m),
			text: strings.Repeat(" ", m.Content[0].Column-1) + "enabled: " + val + "\n",
		})
		m.Content = append(m.Content, str("enabled"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: val})
	}

	e.dirty[path] = true

	return nil
}

// label names a company entry for a message: its name, or "the file" for a site file's mapping.
func label(m *yaml.Node) string {
	if n := value(m, "name"); n != nil {
		return strconv.Quote(n.Value)
	}

	return "the file"
}

func str(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }

// newEntry is a company entry as the data files write one: a name and a flow-style match.
func newEntry(c companiesadmin.FileCompany) *yaml.Node {
	match := &yaml.Node{
		Kind: yaml.MappingNode, Style: yaml.FlowStyle,
		Content: []*yaml.Node{str("site"), str(c.Site), str("id"), str(c.ID)},
	}

	return &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
		str("name"), str(c.Name),
		str("match"), {Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: []*yaml.Node{match}},
	}}
}
