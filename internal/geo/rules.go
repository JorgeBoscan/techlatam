package geo

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Reason codes the rules give (data-model.md, eligibility.v1).
const (
	reasonPlace      = "place"
	reasonRegion     = "region"
	reasonUnresolved = "unresolved_place"
	reasonNoPlace    = "no_place"
	reasonExclusion  = "exclusion"
	reasonMissing    = "missing_region"
	// reasonRemoteWithoutPlace: the places came from the remote_without_place setting, not from the job.
	reasonRemoteWithoutPlace = "remote_without_place"
	// reasonDefaultCountry: the country came from the default_country setting, not from the job.
	reasonDefaultCountry = "default_country"

	// rulesVersion identifies this code. Change it whenever the rules below change, so that stored results are
	// re-evaluated (the stored rule set version includes the evaluator's version).
	rulesVersion = "rules/8"

	// worldwideRegion is the name of the region that means "anywhere". FR-020 requires the data to hold it.
	worldwideRegion = "worldwide"

	// edgeChars are dropped, with spaces, from both ends of a part: what is left of "Remote - LATAM" once the word
	// "Remote" is taken out. Brackets are handled apart (trimBrackets), because they can belong to a name.
	edgeChars = "-–—:"
)

var (
	// Evaluate is the eligibility rules (FR-009, FR-021). init registers it as the evaluator Current returns.
	Evaluate = Evaluator{Version: rulesVersion, Evaluate: evaluate}

	// separator is what always splits one location text into parts: / ; | and a hyphen with a space on each side
	// (ARCHITECTURE section 8; spec: dash splits, even with no remote word). A hyphen inside a word ("Guinea-Bissau")
	// does not split. The words, such as "or", come from the data (KindSeparator), in every language, English too
	// (FR-008). Commas are handled apart, because "City, Country" needs the comma parts of one piece of text.
	separator = regexp.MustCompile(`[/;|]|\s+-\s+`)

	// startBracket and endBracket are a bracketed group at the start or the end of a part. cutMode takes it off when
	// what is inside is only a work-mode word from the data (KindWorkMode).
	startBracket = regexp.MustCompile(`^\s*[(\[]([^()\[\]]*)[)\]]`)
	endBracket   = regexp.MustCompile(`[(\[]([^()\[\]]*)[)\]]\s*$`)
)

// outcome collects what the parts of an input resolved to.
type outcome struct {
	countries  []string
	regions    []Place  // the regions named, with their countries
	removed    []string // countries an exclusion took out, from every entry (spec: exclusions)
	unresolved []string
	place      bool // a country was named, directly or by a country code
	missing    bool // a place named LATAM or worldwide, and the data lacks that region
	excluded   bool // an entry has an exclusion word
	named      bool // some location part names something, known or not (the source codes are then not used)
	unknown    bool // the job is unknown whatever else is listed
	setting    bool // the places came from remote_without_place
	defaulted  bool // the country came from default_country
}

func init() { current = Evaluate }

// evaluate maps the places of one job to the countries that can apply. It never returns restricted (Decide does
// that for red flags) and uses no job text beyond the places themselves. The work mode is not used: a hybrid or
// onsite job lists the country of its place like a remote one (A-8).
func evaluate(g *Gazetteer, in Input) Result {
	var o outcome
	for _, location := range in.Locations {
		o.addLocation(g, location)
	}
	o.addCodes(g, in.CountryCodes)
	o.addRemoteWithoutPlace(g, in)
	o.addDefaultCountry(g, in)
	return o.result()
}

// addRemoteWithoutPlace gives a remote job that names no place, and has no source country code, what its site or
// company says that means (remote_without_place): worldwide, or its remote_region. "unknown", or no setting, leaves
// the job unknown. A region the data lacks is a missing region, so the job stays unknown.
func (o *outcome) addRemoteWithoutPlace(g *Gazetteer, in Input) {
	if in.WorkMode != "remote" || in.Settings == nil || !o.empty() {
		return
	}
	var region string
	switch in.Settings.RemoteWithoutPlace {
	case worldwideRegion: // the setting's value is the region's name
		region = worldwideRegion
	case "region":
		region = in.Settings.RemoteRegion
	default:
		return
	}
	o.setting = true
	o.add(g.Lookup(region), region)
}

// addDefaultCountry gives a job that names no place, has no usable source country code, and got nothing from
// remote_without_place, the country of its site's or company's default_country setting. It is the last resort: a
// place, a code and remote_without_place all come first. The setting is checked at load (it must be a country the
// gazetteer knows), so one that is not a country here is ignored and the job stays unknown.
func (o *outcome) addDefaultCountry(g *Gazetteer, in Input) {
	if in.Settings == nil || in.Settings.DefaultCountry == "" || !o.empty() {
		return
	}
	if p := g.LookupCode(in.Settings.DefaultCountry); p.Kind == CountryPlace {
		o.countries, o.defaulted = append(o.countries, p.Country), true
	}
}

// empty reports whether nothing at all was found: no place, known or not, and nothing that makes the job unknown.
func (o *outcome) empty() bool {
	return !o.named && !o.unknown && !o.missing && !o.excluded && len(o.countries)+len(o.unresolved) == 0
}

// addCodes adds the source's own country codes, and only when no location part names a place (spec edge cases:
// the list is empty, or holds only remote words or text without letters). This is the one place where that is
// decided. A code is a country only here, never in free text.
func (o *outcome) addCodes(g *Gazetteer, codes []string) {
	if o.named {
		return
	}
	for _, code := range codes {
		if hasLetter(code) { // a blank or letterless code is no place to count
			o.add(g.LookupCode(code), strings.TrimSpace(code))
		}
	}
}

// addLocation resolves one location entry. Separate entries are separate parts, like a separator inside one text.
// An exclusion word splits the entry into the places it names and the places it takes out (spec: exclusions).
func (o *outcome) addLocation(g *Gazetteer, location string) {
	marks := g.Find(KindExclusion, location)
	if known(g, location) { // a known full name wins over a word inside it
		marks = nil
	}
	switch {
	case len(marks) == 0:
		o.addBase(g, location, false)
	case len(marks) > 1: // a second exclusion word in one text cannot be worked out
		o.excluded, o.named, o.unknown = true, true, true
	default:
		// Everything after the first exclusion word is excluded. The match may include a neighbor character
		// (Find), which the cleaning of the parts takes away.
		o.excluded = true
		o.addBase(g, location[:marks[0][0]], true)
		o.addExcluded(g, location[marks[0][1]:])
	}
}

// addBase resolves the places of a text. In an entry with an exclusion word, an unresolved or missing base part,
// or no base at all, makes the whole job unknown (spec: exclusions).
func (o *outcome) addBase(g *Gazetteer, text string, exclusion bool) {
	groups := split(g, text)
	if len(groups) == 0 {
		o.unknown = o.unknown || exclusion
		return
	}
	// Parts that are all city aliases name no place the rules can use, so the source's country codes still count
	// (spec: city alias with a country code).
	o.named = o.named || !allCityAliases(g, groups)
	before := len(o.unresolved)
	if twoLettersAfterCountry(g, groups) {
		// "Lebanon, NH": the text is unknown, lists nothing, and is recorded as unresolved (spec: country then
		// two letters). Other entries still count.
		o.unresolved = append(o.unresolved, strings.TrimSpace(text))
	} else {
		whole := known(g, text)
		for _, parts := range groups {
			o.addGroup(g, parts, whole)
		}
	}
	if exclusion && len(o.unresolved) > before {
		o.unknown = true
	}
}

// addGroup resolves the comma parts of one piece of text.
func (o *outcome) addGroup(g *Gazetteer, parts []string, whole bool) {
	if worldwideBesideCountry(g, parts) {
		// "Anywhere, Chile": the job is unknown, as for an exclusion that cannot be worked out (spec: Anywhere).
		// Another separator ("Chile / Worldwide") keeps the pieces apart, so it never gets here.
		o.unknown = true
		o.unresolved = append(o.unresolved, strings.Join(parts, ", "))
		return
	}
	// A bracket without a partner that the end cleaning could not remove, as in "LATAM (Brazil, Chile)": we
	// cannot say what the text means, so the part is recorded as unresolved and the job is unknown, whatever
	// else it lists (spec, edge cases: an unmatched bracket, "Prefer unknown"). The exception is a text that is
	// itself a known place.
	for _, part := range parts {
		if !whole && unmatched(part) {
			o.unknown = true
			o.unresolved = append(o.unresolved, part)
		}
	}
	// "City, Country": exactly two parts, a known country second and a first part that does not resolve to a
	// country or region (a missing region counts as one). An alias counts only if it resolves to one of those,
	// so an alias for a city does not. The city is not counted as unresolved: the country after the comma decides.
	// A bare city, with no country after it, resolves only through a geo alias that points to a country; an alias
	// that points to a city stays unresolved.
	if len(parts) == 2 && g.Lookup(parts[1]).Kind == CountryPlace && g.Lookup(parts[0]).Kind == Unresolved {
		parts = parts[1:]
	}
	for _, part := range parts {
		o.addPart(g, part)
	}
}

// addPart records one part. A part that is no place by itself may name one region among other words, which then
// counts; if the rest of the part names another known country or region, the whole job is unknown instead
// ("LATAM nothing Brazil", "LatAm and Chile"). Either way the part is recorded as unresolved as usual (spec: region
// inside a longer part).
func (o *outcome) addPart(g *Gazetteer, part string) {
	p := g.Lookup(part)
	o.add(p, part)
	if p.Kind != Unresolved {
		return
	}
	inside := g.placesInside(part)
	switch {
	case len(inside) == 1 && isRegion(inside[0]):
		o.add(inside[0], part)
	case len(inside) > 1 && slices.ContainsFunc(inside, isRegion):
		o.unknown = true
	}
}

// addExcluded takes out the places after an exclusion word. A country is taken out of the whole result, even if
// another entry names it, and a region takes out all its countries. A part that does not resolve, a missing
// region makes the job unknown (spec: exclusions). Nothing at all after the word excludes nothing: the job gives
// its base ("LATAM except"). City matching is not done here, so "São Paulo, Brazil" is not a country.
func (o *outcome) addExcluded(g *Gazetteer, text string) {
	groups := split(g, text)
	if len(groups) == 0 {
		return
	}
	o.named = true
	for _, parts := range groups {
		for _, part := range parts {
			switch p := g.Lookup(part); p.Kind {
			case CountryPlace:
				o.removed = append(o.removed, p.Country)
			case RegionPlace:
				o.removed = append(o.removed, p.Countries...)
			default:
				o.unknown = true
				o.add(p, part)
			}
		}
	}
}

// add records one resolved place. text is what the job said, kept only when it could not be resolved. A region the
// data lacks, other than LATAM and worldwide, is one of those: a country listed beside it stays (FR-022).
func (o *outcome) add(p Place, text string) {
	switch p.Kind {
	case CountryPlace:
		o.countries = append(o.countries, p.Country)
		o.place = true
	case RegionPlace:
		o.countries = append(o.countries, p.Countries...)
		o.regions = append(o.regions, p)
	case MissingRegion:
		o.missing = true
	default:
		o.unresolved = append(o.unresolved, text)
	}
}

// result turns the collected places into a Result. An unworkable exclusion, an unmatched bracket, or a missing
// LATAM or worldwide makes the job unknown whatever else is listed (FR-021). Otherwise it is eligible when any
// country is left after the exclusions, and unknown when none is, which is also the answer for "Remote" alone
// (Story 1, scenario 4). A place that did not resolve is kept either way (edge case "Chile or Atlantis").
// A region is named only if it kept all its countries.
func (o *outcome) result() Result {
	countries := slices.DeleteFunc(unique(o.countries), func(c string) bool { return slices.Contains(o.removed, c) })
	eligible := !o.unknown && !o.missing && len(countries) > 0
	e := Eligibility{Countries: []string{}, Regions: []string{}, Status: StatusUnknown}
	if eligible {
		e.Status, e.Countries, e.Regions = StatusEligible, countries, o.regionNames()
	}
	e.Reasons = o.reasons(eligible)
	return Result{Eligibility: e, Unresolved: unique(o.unresolved)}
}

// regionNames lists the regions named, leaving out any that lost a country to an exclusion.
func (o *outcome) regionNames() []string {
	var names []string
	for _, r := range o.regions {
		if !slices.ContainsFunc(r.Countries, func(c string) bool { return slices.Contains(o.removed, c) }) {
			names = append(names, r.Region)
		}
	}
	return unique(names)
}

// reasons says why the answer is what it is, sorted. An unknown job always gets at least one reason.
func (o *outcome) reasons(eligible bool) []string {
	var reasons []string
	for _, r := range []struct {
		on   bool
		code string
	}{
		{o.excluded, reasonExclusion},
		{o.missing, reasonMissing},
		{eligible && o.place, reasonPlace},
		{eligible && len(o.regionNames()) > 0, reasonRegion},
		{len(o.unresolved) > 0, reasonUnresolved},
		{o.setting, reasonRemoteWithoutPlace},
		{o.defaulted, reasonDefaultCountry},
	} {
		if r.on {
			reasons = append(reasons, r.code)
		}
	}
	if len(reasons) == 0 {
		reasons = append(reasons, reasonNoPlace)
	}
	slices.Sort(reasons)
	return reasons
}

// known reports whether the whole text is a known place: a country, a region, or an alias for one.
func known(g *Gazetteer, text string) bool { return g.Lookup(text).Kind != Unresolved }

// allCityAliases reports whether every part is an alias that points to a city (a target that is no country and no
// region), as "Georgia" does to "Atlanta". A clash between aliases is not a city.
func allCityAliases(g *Gazetteer, groups [][]string) bool {
	for _, parts := range groups {
		for _, part := range parts {
			target, ok := g.aliases[normalize(part)]
			if !ok || target == ambiguous || g.target(target).Kind != Unresolved {
				return false
			}
		}
	}
	return len(groups) > 0
}

// placesInside lists the distinct known places (a missing LATAM or worldwide counts) whose name or alias appears, as
// whole words, inside a part. It is called only for a part that is no place by itself. A name inside another name
// is not told apart (ponytail: no longest-first rule until the data holds names that nest).
func (g *Gazetteer) placesInside(part string) []Place {
	padded := " " + wordsOf(part) + " "
	keys := slices.Collect(maps.Keys(g.aliases))
	keys = slices.AppendSeq(keys, maps.Keys(g.regionKey))
	keys = slices.AppendSeq(keys, maps.Keys(knownRegions))
	keys = slices.AppendSeq(keys, maps.Keys(g.names))
	found := map[string]Place{} // by what the place is, so that two names for one place count once
	for _, key := range keys {
		if w := wordsOf(key); w != "" && strings.Contains(padded, " "+w+" ") {
			if p := g.Lookup(key); p.Kind != Unresolved {
				found[string(p.Kind)+"|"+p.Region+"|"+p.Country] = p
			}
		}
	}
	return slices.Collect(maps.Values(found))
}

func isRegion(p Place) bool { return p.Kind == RegionPlace || p.Kind == MissingRegion }

// wordsOf lowercases and drops accents (normalize), and turns every character that is no letter or digit into a space.
func wordsOf(text string) string {
	return strings.Join(strings.FieldsFunc(normalize(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

// split cuts a text into pieces at the separators, and each piece into cleaned comma parts. A text that is itself
// a known place's full name is not cut ("Uno o Dos" aliased to Chile), because words inside a known name are not
// separators or remote words (spec: words from data).
func split(g *Gazetteer, text string) [][]string {
	if known(g, text) {
		return [][]string{{strings.TrimSpace(text)}}
	}
	ranges := g.Find(KindSeparator, text)
	for _, m := range separator.FindAllStringIndex(text, -1) {
		ranges = append(ranges, [2]int{m[0], m[1]})
	}
	var groups [][]string
	for _, piece := range cut(text, ranges) {
		if parts := commaParts(g, piece); len(parts) > 0 {
			groups = append(groups, parts)
		}
	}
	return groups
}

// cut returns what lies between the ranges, which may overlap.
func cut(text string, ranges [][2]int) []string {
	slices.SortFunc(ranges, func(a, b [2]int) int { return cmp.Compare(a[0], b[0]) })
	var pieces []string
	pos := 0
	for _, r := range ranges {
		if r[0] < pos { // inside an earlier separator
			pos = max(pos, r[1])
			continue
		}
		pieces = append(pieces, text[pos:r[0]])
		pos = r[1]
	}
	return append(pieces, text[pos:])
}

// commaParts splits on commas and drops parts that are not places once remote wording and edge characters are
// gone: empty ones, ones without a letter, such as "." or "100%", and ones that are only a work-mode word
// ("Hybrid", v1-04). Remote words alone are not unresolved places.
// Remote wording goes after the splitting, so that taking it out cannot join the words around it into a separator.
func commaParts(g *Gazetteer, piece string) []string {
	var parts []string
	for _, part := range strings.Split(piece, ",") {
		part = cleanPart(g, part)
		if hasLetter(part) && !onlyMode(g, part) {
			parts = append(parts, part)
		}
	}
	return parts
}

// cleanPart takes remote wording, edge characters and brackets that only frame the part off its two ends, until
// nothing more comes off. It removes nothing from inside a part, so it never joins what was apart: "Chi()le" and
// "United Remote States" stay as they are.
func cleanPart(g *Gazetteer, part string) string {
	for {
		next := trimBrackets(strings.TrimFunc(cutRemote(g, cutMode(g, part)), isEdge))
		if next == part {
			return part
		}
		part = next
	}
}

// cutRemote takes one remote word from the data (KindRemote) off the end or the start of the part, with the
// brackets touching it.
func cutRemote(g *Gazetteer, part string) string {
	found := g.Find(KindRemote, part)
	if len(found) == 0 {
		return part
	}
	if last := found[len(found)-1]; strings.Trim(part[last[1]:], " )]") == "" {
		return part[:last[0]]
	}
	if first := found[0]; strings.Trim(part[:first[0]], " ([") == "" {
		return part[first[1]:]
	}
	return part
}

// cutMode takes a bracketed group off the start or the end of the part when it holds only a work-mode word from the
// data: "(Hybrid)" in "Chile (Hybrid)" is not a place (spec: work mode in brackets).
func cutMode(g *Gazetteer, part string) string {
	for _, re := range []*regexp.Regexp{startBracket, endBracket} {
		if m := re.FindStringSubmatchIndex(part); m != nil && onlyMode(g, part[m[2]:m[3]]) {
			return part[:m[0]] + part[m[1]:]
		}
	}
	return part
}

// onlyMode reports whether text is one work-mode word and nothing else but spaces.
func onlyMode(g *Gazetteer, text string) bool {
	found := g.Find(KindWorkMode, text)
	return len(found) == 1 && strings.TrimSpace(text[:found[0][0]]+text[found[0][1]:]) == ""
}

func isEdge(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(edgeChars, r) }

// trimBrackets takes off brackets that only frame a part, as in "(LATAM)" or "[LATAM]", and a bracket at an end
// that has no partner, as in "Chile (" or "Argentina)" (what a split inside the brackets leaves). Brackets that
// belong to a name stay: "Myanmar (Burma)" is one place.
func trimBrackets(part string) string {
	for _, pair := range []string{"()", "[]"} {
		open, shut := pair[:1], pair[1:]
		o, c := strings.Count(part, open), strings.Count(part, shut)
		switch {
		case o == 1 && c == 1 && strings.HasPrefix(part, open) && strings.HasSuffix(part, shut):
			return part[1 : len(part)-1]
		case o > c:
			part = strings.TrimSuffix(strings.TrimPrefix(part, open), open)
		case c > o:
			part = strings.TrimSuffix(strings.TrimPrefix(part, shut), shut)
		}
	}
	return part
}

// unmatched reports whether a round or square bracket in the part has no partner.
func unmatched(part string) bool {
	return strings.Count(part, "(") != strings.Count(part, ")") || strings.Count(part, "[") != strings.Count(part, "]")
}

// twoLettersAfterCountry reports whether a country is followed, anywhere later in the same location text, by a
// part of two letters that is no known place: "Lebanon, NH", "Lebanon / NH", "Lebanon, N.H.", "Lebanon, Ohio, NH",
// "Chile / Atlantis, NH". The whole text counts, across every separator (spec: country then two letters, the whole
// location text; Prefer unknown). "Canada, US" is not one, because US is a known place. Only a two-letter part
// after the country counts: before it, as in "NH, Lebanon", the City, Country rule reads the part as a city.
func twoLettersAfterCountry(g *Gazetteer, groups [][]string) bool {
	seen := false // a country came earlier in this text
	for _, parts := range groups {
		for _, part := range parts {
			p := g.Lookup(part)
			if seen && p.Kind == Unresolved && twoLetterPart(part) {
				return true
			}
			seen = seen || p.Kind == CountryPlace
		}
	}
	return false
}

// twoLetterPart reports whether a part is two letters and nothing else that counts: "NH" and "N.H." but not "N1".
func twoLetterPart(part string) bool {
	letters := 0
	for _, r := range part {
		switch {
		case unicode.IsDigit(r):
			return false
		case unicode.IsLetter(r):
			letters++
		}
	}
	return letters == 2
}

// worldwideBesideCountry reports whether one comma text holds the worldwide region (or its alias, such as
// "Anywhere") and a country.
func worldwideBesideCountry(g *Gazetteer, parts []string) bool {
	world, country := false, false
	for _, part := range parts {
		switch p := g.Lookup(part); p.Kind {
		case CountryPlace:
			country = true
		case RegionPlace, MissingRegion:
			world = world || strings.EqualFold(p.Region, worldwideRegion)
		}
	}
	return world && country
}

// hasLetter reports whether text has a Unicode letter. Text without one cannot name a place.
func hasLetter(text string) bool { return strings.IndexFunc(text, unicode.IsLetter) >= 0 }
