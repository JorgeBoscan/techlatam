package main

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"testing/fstest"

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

// editor applies an export to an in-memory copy of a data repo checkout, editing the YAML as nodes so comments, order
// and flow style survive.
type editor struct {
	files fstest.MapFS
	nodes map[string]*yaml.Node // the parsed document of every file looked at, by path
	dirty map[string]bool       // the paths whose document changed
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

		setEnabled(entry, c.Enabled)
		e.dirty[path] = true
	case !c.Enabled:
		say(stdout, "skipped %s: not in the checkout, so already off", target)
	case c.Name == "":
		return fmt.Errorf("%s is not in the checkout and the export gives no name to add it by", target)
	default:
		e.appendAdded(c)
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

	setEnabled(doc.Content[0], s.Enabled)
	e.dirty[path] = true

	return nil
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

// appendAdded adds the company to admin-added.yaml, creating the file with a header comment when it is not there.
func (e *editor) appendAdded(c companiesadmin.FileCompany) {
	doc := e.nodes[addedFile]
	if doc == nil {
		if got, _ := e.doc(addedFile); got != nil && got.Kind == yaml.DocumentNode && len(got.Content) == 1 {
			doc = got
		} else {
			doc = &yaml.Node{
				Kind: yaml.DocumentNode, HeadComment: addedHeader,
				Content: []*yaml.Node{{Kind: yaml.SequenceNode}},
			}
			e.nodes[addedFile] = doc
		}
	}

	seq := doc.Content[0]
	seq.Content = append(seq.Content, newEntry(c))
	e.dirty[addedFile] = true
}

// encode is the new body of every file that changed.
func (e *editor) encode() (map[string][]byte, error) {
	out := map[string][]byte{}

	for p := range e.dirty {
		body, err := encodeYAML(e.nodes[p])
		if err != nil {
			return nil, fmt.Errorf("writing %s: %w", p, err)
		}

		out[p] = body
	}

	return out, nil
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

// setEnabled sets or replaces the enabled key of a mapping node. It is always written explicitly, true included.
func setEnabled(m *yaml.Node, on bool) {
	val := "false"
	if on {
		val = "true"
	}

	if v := value(m, "enabled"); v != nil {
		v.Kind, v.Tag, v.Value, v.Style = yaml.ScalarNode, "!!bool", val, 0

		return
	}

	m.Content = append(m.Content, str("enabled"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: val})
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
