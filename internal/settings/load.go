package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"sort"
	"strings"

	"golang.org/x/text/language"
	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/datafile"
	scoring "github.com/JorgeBoscan/techlatam/internal/match"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// Size limits for one settings set (NFR-003), checked before anything is parsed.
const (
	MaxFiles = 500
	MaxBytes = 5 << 20 // 5 MiB in total

	maxLines = 50 // problems printed, then "and N more" (NFR-005)

	globalFile   = "settings/global.yaml"
	weightsFile  = "scoring/weights.yaml"
	sitesDir     = "settings/sites/"
	companiesDir = "settings/companies/"
)

// pairs are the (X, add_X) field indexes of Attrs, read from the yaml tags so
// that no list of attributes lives in code. add_red_flags has no X, so it is no pair.
var pairs = func() (out []struct {
	x, add int
	name   string
}) {
	t := reflect.TypeFor[Attrs]()
	byName := map[string]int{}
	for i := range t.NumField() {
		byName[tagName(t.Field(i))] = i
	}
	for i := range t.NumField() {
		if x, ok := byName[strings.TrimPrefix(tagName(t.Field(i)), "add_")]; ok && x != i {
			out = append(out, struct {
				x, add int
				name   string
			}{x, i, tagName(t.Field(x))})
		}
	}
	return out
}()

// Problem is one thing wrong with a set. Messages never carry a value or key
// from a file: only the file, a path built from schema field names and the rule.
type Problem struct {
	File string
	Path string // dotted field path, "entry N: " first for a company file
	Rule string
}

// ValidationError lists every problem found in a set. WP03 and WP11 render it;
// HTTP maps it to `details`.
type ValidationError struct{ Problems []Problem }

// checker runs the cross-file rules (data-model.md), collecting every problem
// once. Nothing it writes carries a value from a file.
type checker struct {
	set   *Set
	probs []Problem
	seen  map[Problem]bool
}

// entry is one place attributes are written: global defaults, a site or a company.
type entry struct {
	file   string
	prefix string // "defaults.", "" or "entry N: "
	attrs  *Attrs
	co     *Company // set for a company entry
}

// Error prints "file: path: rule", one problem per line, at most 50 lines and
// then "and N more".
func (e *ValidationError) Error() string {
	var lines []string
	for i, p := range e.Problems {
		if i == maxLines {
			lines = append(lines, fmt.Sprintf("and %d more", len(e.Problems)-maxLines))
			break
		}
		var parts []string
		for _, s := range []string{p.File, p.Path, p.Rule} {
			if s != "" {
				parts = append(parts, s)
			}
		}
		lines = append(lines, strings.Join(parts, ": "))
	}
	return strings.Join(lines, "\n")
}

// Load validates fsys and decodes it into a Set. It returns a *ValidationError
// listing every problem, or nil and the Set. A value the code does not support
// is an error, never a fallback (FR-009).
func Load(fsys fs.FS, v *schema.Validator) (*Set, error) {
	if p := sizeProblem(fsys); p != nil {
		return nil, &ValidationError{Problems: []Problem{*p}}
	}
	if err := datafile.Validate(fsys, v); err != nil {
		return nil, &ValidationError{Problems: fromDatafile(err)}
	}
	s, probs := decode(fsys)
	if len(probs) == 0 {
		probs = (&checker{set: s, seen: map[Problem]bool{}}).run()
	}
	if p := scoringProblem(fsys, v); p != nil {
		probs = append(probs, *p)
	}
	if len(probs) > 0 {
		return nil, &ValidationError{Problems: probs}
	}
	return s, nil
}

// scoringProblem runs the scorer's own loader (match.Load) on the set's weights
// file, so rules the schema cannot express (maxima adding up to 100, the default
// family, the confidence order) refuse the set at activation instead of failing
// every scoring request later. The rule is fixed text: match.Load's message
// names families, which are keys from the file.
func scoringProblem(fsys fs.FS, v *schema.Validator) *Problem {
	if _, err := scoring.Load(fsys, v); err != nil {
		const rule = "fails the scoring checks (component maxima, default family, confidence order)"
		return &Problem{File: weightsFile, Rule: rule}
	}
	return nil
}

// sizeProblem enforces MaxFiles and MaxBytes by walking the tree without reading it.
func sizeProblem(fsys fs.FS) *Problem {
	files, bytes := 0, int64(0)
	err := fs.WalkDir(fsys, ".", func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}
		files++
		bytes += info.Size()
		return nil
	})
	switch {
	case err != nil:
		return &Problem{Rule: "cannot read the settings folder"}
	case files > MaxFiles:
		return &Problem{Rule: fmt.Sprintf("more than %d files", MaxFiles)}
	case bytes > MaxBytes:
		return &Problem{Rule: fmt.Sprintf("more than %d MiB in total", MaxBytes>>20)}
	}
	return nil
}

// fromDatafile turns Validate's joined errors into problems: the file is what
// comes before the first ": ", the rest (already private by datafile's rules)
// is the rule.
func fromDatafile(err error) []Problem {
	var out []Problem
	var walk func(error)
	walk = func(e error) {
		if j, ok := e.(interface{ Unwrap() []error }); ok {
			for _, c := range j.Unwrap() {
				walk(c)
			}
			return
		}
		file, rule, found := strings.Cut(e.Error(), ": ")
		if !found {
			file, rule = "", e.Error()
		}
		out = append(out, Problem{File: file, Rule: rule})
	}
	walk(err)
	return out
}

// decode reads every data file once into Set.Files (as JSON) and decodes the
// settings files from it. The files have already passed their schemas, so a
// decode failure here is reported without the parser's text.
func decode(fsys fs.FS) (*Set, []Problem) {
	s := &Set{Files: map[string]json.RawMessage{}, Sites: map[string]Site{}, byMatch: map[match]int{}}
	var rels []string
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && path.Ext(p) == ".yaml" { // README.md and the like are not data
			rels = append(rels, p)
		}
		return nil
	})
	sort.Strings(rels)
	var probs []Problem
	for _, rel := range rels {
		raw, err := toJSON(fsys, rel)
		if err == nil {
			s.Files[rel] = raw
			err = s.decodeSettings(rel, raw)
		}
		if err != nil {
			probs = append(probs, Problem{File: rel, Rule: "cannot be decoded"})
		}
	}
	return s, probs
}

// toJSON re-encodes a YAML file as JSON once, at load. Consumers that read YAML
// accept the result because YAML is a superset of JSON.
func toJSON(fsys fs.FS, rel string) (json.RawMessage, error) {
	raw, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return nil, err
	}
	var v any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		return nil, errors.New("yaml")
	}
	return json.Marshal(v)
}

// decodeSettings fills the typed parts of s from one file's JSON.
func (s *Set) decodeSettings(rel string, raw []byte) error {
	switch {
	case rel == globalFile:
		var g struct {
			Global         `yaml:",inline"`
			AdminEmails    []string `yaml:"admin_emails"`
			ExcludedEmails []string `yaml:"metrics_excluded_emails"`
			MinGroup       *int     `yaml:"metrics_min_group"`
			MaxActiveUsers *int     `yaml:"max_active_users"`
			Paused         bool     `yaml:"paused"`
		}
		err := yaml.Unmarshal(raw, &g)
		s.Global, s.maxActiveUsers = g.Global, g.MaxActiveUsers
		s.adminEmails, s.paused = slices.Clone(g.AdminEmails), g.Paused
		s.excludedEmails, s.minGroup = slices.Clone(g.ExcludedEmails), g.MinGroup
		return err
	case strings.HasPrefix(rel, sitesDir):
		var site Site
		err := yaml.Unmarshal(raw, &site)
		site.File = rel
		// keyed by file name, so a wrong key cannot hide another file
		s.Sites[strings.TrimSuffix(path.Base(rel), ".yaml")] = site
		return err
	case strings.HasPrefix(rel, companiesDir):
		var cs []Company
		err := yaml.Unmarshal(raw, &cs)
		for i := range cs {
			cs[i].File, cs[i].Entry = rel, i+1
			for _, m := range cs[i].Match {
				if _, dup := s.byMatch[match{m.Site, m.ID}]; !dup {
					s.byMatch[match{m.Site, m.ID}] = len(s.Companies) + i
				}
			}
		}
		s.Companies = append(s.Companies, cs...)
		return err
	}
	return nil
}

func (c *checker) add(file, path, rule string) {
	p := Problem{File: file, Path: path, Rule: rule}
	if !c.seen[p] {
		c.seen[p] = true
		c.probs = append(c.probs, p)
	}
}

func (c *checker) run() []Problem {
	s := c.set
	entries := make([]entry, 0, 1+len(s.Sites)+len(s.Companies))
	entries = append(entries, entry{file: globalFile, prefix: "defaults.", attrs: &s.Global.Defaults})
	for _, k := range sortedKeys(s.Sites) {
		site := s.Sites[k]
		entries = append(entries, entry{file: site.File, attrs: &site.Attrs})
		c.checkKey(site)
	}
	for i := range s.Companies {
		co := &s.Companies[i]
		entries = append(entries, entry{co.File, fmt.Sprintf("entry %d: ", co.Entry), &co.Attrs, co})
		c.checkMatches(i)
		if co.TaskTimeout > 0 && co.TaskTimeout < s.Global.Run.RequestTimeout {
			c.add(co.File, fmt.Sprintf("entry %d: task_timeout", co.Entry), "is shorter than run.request_timeout")
		}
	}
	c.checkAI()
	c.checkSeniorityBands()
	known := c.knownRegions()
	for _, e := range entries {
		c.checkPairs(e)
		c.checkCountries(e)
		c.checkRemote(e, known)
		c.checkAddSupported(e)
	}
	return c.probs
}

// checkAI: the model in use is one of the models, and no model costs more than the ceiling (an entry with no hosts
// is refused by the schema). The monthly AI run never sends a request to a model that breaks these.
func (c *checker) checkAI() {
	ai := c.set.Global.AI
	if ai.Model == "" && len(ai.Models) == 0 {
		return
	}

	if _, ok := ai.ActiveModel(); !ok {
		c.add(globalFile, "ai.model", "is not the id of an entry of ai.models")
	}

	for i, m := range ai.Models {
		if m.PricePerM.Input > ai.PriceCeilingPerM.Input || m.PricePerM.Output > ai.PriceCeilingPerM.Output {
			c.add(globalFile, fmt.Sprintf("ai.models[%d].price_per_m", i), "is above ai.price_ceiling_per_m")
		}

		if len(m.Hosts) == 0 {
			c.add(globalFile, fmt.Sprintf("ai.models[%d].hosts", i), "needs at least one host")
		}
	}
}

// checkSeniorityBands: band keys are unique and a seniority value is in at most one band. Problems name the entry by
// position, never by key or value.
func (c *checker) checkSeniorityBands() {
	keys, values := map[string]bool{}, map[string]bool{}
	for i, b := range c.set.Global.CountryPages.SeniorityBands {
		at := fmt.Sprintf("country_pages.seniority_bands[%d]", i)
		if keys[b.Key] {
			c.add(globalFile, at+".key", "is not unique")
		}
		keys[b.Key] = true
		for _, v := range b.Seniority {
			if values[v] {
				c.add(globalFile, at+".seniority", "lists a value that is in more than one band")
			}
		}
		for _, v := range b.Seniority {
			values[v] = true
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// checkKey: a site's key matches its file name (settings/sites/lever.yaml has key: lever).
func (c *checker) checkKey(site Site) {
	if strings.TrimSuffix(path.Base(site.File), ".yaml") != site.Key {
		c.add(site.File, "key", "must match the file name")
	}
}

// checkMatches: every match.site has a site entry, and no (site, id) is in two entries.
// A site that exists but is disabled is not an error: the kill switch wins, so Targets
// skips the match silently. A company whose every match is on disabled sites is simply
// never fetched.
func (c *checker) checkMatches(i int) {
	co := c.set.Companies[i]
	prefix := fmt.Sprintf("entry %d: ", co.Entry)
	for j, m := range co.Match {
		at := fmt.Sprintf("%smatch[%d]", prefix, j)
		if _, ok := c.set.Sites[m.Site]; !ok {
			c.add(co.File, at+".site", "no job-site entry for this site")
		}
		if first := c.set.byMatch[match{m.Site, m.ID}]; first != i {
			o := c.set.Companies[first]
			c.add(co.File, at, fmt.Sprintf("same job site and id as %s entry %d", o.File, o.Entry))
		}
	}
}

func tagName(f reflect.StructField) string { return strings.Split(f.Tag.Get("yaml"), ",")[0] }

// checkPairs: X and add_X in one entry is ambiguous.
func (c *checker) checkPairs(e entry) {
	v := reflect.ValueOf(e.attrs).Elem()
	for _, p := range pairs {
		if !v.Field(p.x).IsNil() && !v.Field(p.add).IsNil() {
			c.add(e.file, e.prefix+p.name, "cannot be set together with add_"+p.name)
		}
	}
}

// checkCountries: every country code is a known alpha-2 (the schema checks the pattern).
func (c *checker) checkCountries(e entry) {
	a := e.attrs
	lists := map[string]*[]string{
		"supported_countries": a.SupportedCountries, "add_supported_countries": a.AddSupportedCountries,
		"excluded_countries": a.ExcludedCountries, "add_excluded_countries": a.AddExcludedCountries,
	}
	if a.DefaultCountry != nil {
		lists["default_country"] = &[]string{*a.DefaultCountry}
	}
	for name, m := range map[string]*map[string][]string{"regions": a.Regions, "add_regions": a.AddRegions} {
		if m != nil {
			var all []string
			for _, cs := range *m {
				all = append(all, cs...)
			}
			lists[name] = &all
		}
	}
	for name, l := range lists {
		if l != nil && slices.ContainsFunc(*l, func(code string) bool { return !knownCountry(code) }) {
			c.add(e.file, e.prefix+name, "unknown country code")
		}
	}
}

// knownCountry says whether code is a current ISO 3166 country, by the same
// test internal/geo uses for its gazetteer.
// ponytail: duplicated from geo.countryNames (unexported); export one helper from geo when geo is next touched.
func knownCountry(code string) bool {
	r, err := language.ParseRegion(code)
	return err == nil && r.IsCountry() && r.Canonicalize() == r && r.M49() != 0
}

// knownRegions are the region names in geo/regions.yaml.
func (c *checker) knownRegions() map[string]bool {
	var regions []struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(c.set.Files["geo/regions.yaml"], &regions) // the schema already passed
	names := map[string]bool{}
	for _, r := range regions {
		names[r.Name] = true
	}
	return names
}

// checkAddSupported: add_supported_countries needs a supported_countries in a lower layer
// of every chain the entry takes part in; otherwise there is nothing to add to.
func (c *checker) checkAddSupported(e entry) {
	if e.attrs.AddSupportedCountries == nil {
		return
	}
	for _, chain := range c.chainsOf(e) {
		if !slices.ContainsFunc(
			chain[:len(chain)-1],
			func(l layered) bool { return l.attrs.SupportedCountries != nil },
		) {
			c.add(e.file, e.prefix+"add_supported_countries",
				"needs supported_countries in a lower layer; write supported_countries instead")
		}
	}
}

// checkRemote: remote_without_place: region needs a remote_region, and any remote_region
// named must exist after layering (the geo regions, plus regions and add_regions from the global
// defaults down to this entry). It runs for an entry that sets one of those
// attributes, over every layer chain the entry takes part in.
func (c *checker) checkRemote(e entry, known map[string]bool) {
	a := e.attrs
	if a.RemoteWithoutPlace == nil && a.RemoteRegion == nil && a.Regions == nil && a.AddRegions == nil {
		return
	}
	for _, chain := range c.chainsOf(e) {
		if rule, field := remoteProblem(resolveLayers(chain), known); rule != "" {
			c.add(e.file, e.prefix+field, rule)
		}
	}
}

// remoteProblem is the rule broken by eff's remote_without_place and remote_region, if any.
// A remote_region that is named must exist, whatever remote_without_place says.
func remoteProblem(eff Effective, known map[string]bool) (rule, field string) {
	if !eff.RemoteRegion.Set {
		if eff.RemoteWithoutPlace.Value == "region" {
			return "region needs remote_region", "remote_without_place"
		}
		return "", ""
	}
	if _, defined := eff.Regions.Items[eff.RemoteRegion.Value]; !defined && !known[eff.RemoteRegion.Value] {
		return "names a region that does not exist", "remote_region"
	}
	return "", ""
}

// chainsOf lists the layer chains that end at e: the defaults alone, a site on
// the defaults, or a company on the defaults and each of its sites.
func (c *checker) chainsOf(e entry) [][]layered {
	s := c.set
	base := layered{LayerGlobal, &s.Global.Defaults}
	switch {
	case e.attrs == &s.Global.Defaults:
		return [][]layered{{base}}
	case strings.HasPrefix(e.file, sitesDir):
		return [][]layered{{base, {LayerSite, e.attrs}}}
	}
	var out [][]layered
	for _, m := range e.co.Match {
		if site, ok := s.Sites[m.Site]; ok {
			out = append(out, []layered{base, {LayerSite, &site.Attrs}, {LayerCompany, e.attrs}})
		}
	}
	return out
}
