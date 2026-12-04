package geotest

import (
	"slices"

	"github.com/JorgeBoscan/techlatam/internal/geo"
)

// The cases added when the location rules were decided (2026-12-04). Each group is one section of the spec, and
// every case's source is in stated (geotest_test.go).

// reopened returns every case added by that decision, except the four existing cases whose answer changed.
func reopened() []Case {
	return slices.Concat(
		sourceCodes(),
		exclusionsMore(),
		twoLetters(),
		anywhere(),
		words(),
		earlierFixes(),
		decisions(),
	)
}

// decisions: the five location decisions of 2026-12-04, each with its opposite where the spec gives one. The
// names start with dash-, dashremote-, inside-region-, citycode- and bracket-mode-.
func decisions() []Case {
	co, mx := []string{"CO"}, []string{"MX"}
	return []Case{
		yes("dash-northeast-us", full, in("remote", "Northeast - United States"), "US"),
		yes("dash-home-based-worldwide", full, in("remote", "Home based - Worldwide"), world...),
		yes("dash-without-spaces-stays-whole", full, in("remote", "Guinea-Bissau"), "GW"),
		yes("dashremote-brazil", full, in("remote", "Brazil - Remote"), "BR").skips("Remote"),
		yes("dashremote-sao-paulo-brazil", full, in("remote", "São Paulo, Brazil - Remote"), "BR"),
		yes("inside-region-namer-latam", full, in("remote", "NAMER and LatAm"), latam...).mentions("NAMER"),
		no("inside-region-whole-words-only", full, in("remote", "LATAMX")).records("LATAMX"),
		// The rest of the part names no known place: the region counts, the rest is recorded.
		yes("inside-region-teams-across-latam", full, in("remote", "Teams across LatAm"), latam...).
			mentions("Teams", "across"),
		// The rest of the part names a known country: the part is not read, so it is unknown.
		no("inside-region-latam-and-chile", full, in("remote", "LatAm and Chile")),
		// Another entry or part that names a country does not rescue it: the whole job is unknown.
		no("inside-region-latam-and-chile-beside-argentina", full, in("remote", "LatAm and Chile", "Argentina")),
		no("inside-region-latam-and-chile-slash-argentina", full, in("remote", "LatAm and Chile / Argentina")),
		yes("citycode-bogota-co", cityAlias, src(co, "Bogota"), "CO"),
		yes("citycode-bogota-mx-known-gap", cityAlias, src(mx, "Bogota"), "MX"),
		yes("citycode-bogota-and-chile", cityAlias, src(co, "Bogota", "Chile"), "CL"),
		yes("bracket-mode-chile-hybrid", full, in("", "Chile (Hybrid)"), "CL").skips("(Hybrid)", "Hybrid"),
	}
}

// yes is a case that must be eligible in exactly these countries.
func yes(name, dataset string, input geo.Input, countries ...string) Case {
	return Case{
		Name:      name,
		Dataset:   dataset,
		Input:     input,
		Status:    geo.StatusEligible,
		Exact:     true,
		Countries: countries,
	}
}

// no is a case that must be unknown, with no country.
func no(name, dataset string, input geo.Input) Case {
	return Case{Name: name, Dataset: dataset, Input: input, Status: geo.StatusUnknown, Exact: true}
}

// without says that these regions must not be named in the result (a region that lost a country).
func (c Case) without(regions ...string) Case { c.NoRegions = regions; return c }

// records says that these places must be recorded as unresolved.
func (c Case) records(places ...string) Case { c.Unresolved = places; return c }

// mentions says that some recorded unresolved text must hold each word whole, because the spec does not say which
// text of a part is recorded.
func (c Case) mentions(words ...string) Case { c.Mentioned = words; return c }

// skips says that these texts must not be recorded as unresolved.
func (c Case) skips(places ...string) Case { c.Unrecorded = places; return c }

// because says that these reason codes must be present.
func (c Case) because(reasons ...string) Case { c.Reasons = reasons; return c }

// src is a remote job with the places and the country codes a source sent in separate fields.
func src(codes []string, places ...string) geo.Input {
	return geo.Input{Locations: places, CountryCodes: codes, WorkMode: "remote"}
}

// sourceCodes: the source's own country code is used only when no part names anything (spec edge cases).
func sourceCodes() []Case {
	cl, ca := []string{"CL"}, []string{"CA"}
	return []Case{
		yes("src-remote-cl", full, src(cl, "Remote"), "CL"),
		yes("src-remoto-cl", full, src(cl, "Remoto"), "CL"),
		yes("src-remote-remoto-cl", full, src(cl, "Remote", "Remoto"), "CL"),
		yes("src-no-letters-cl", full, src(cl, "100%"), "CL"),
		no("src-remoto-no-words-cl", noRemote, src(cl, "Remoto")),
		no("src-atlantis-ca", full, src(ca, "Atlantis")),
		no("src-remote-atlantis-ca", full, src(ca, "Remote", "Atlantis")),
		no("src-lebanon-nh-ca", full, src(ca, "Lebanon, NH")),
		no("src-except-brazil-cl", full, src(cl, "except Brazil")),
		yes("src-latam-us", full, src([]string{"US"}, "LATAM"), latam...),
		yes("src-chile-br", full, src([]string{"BR"}, "Chile"), "CL"),
		no("src-latam-missing-cl", noLatam, src(cl, "LATAM")).because("missing_region"),
	}
}

// exclusionsMore: the other phrasings, and what is left when an exclusion meets other entries (spec, Exclusions).
func exclusionsMore() []Case {
	return []Case{
		yes("exclusion-not", full, in("remote", "LATAM, not Brazil"), latamNoBR...).without("LATAM"),
		yes("exclusion-sin", full, in("remote", "LATAM, sin Brasil"), latamNoBR...).without("LATAM"),
		yes("exclusion-menos", full, in("remote", "LATAM, menos Brasil"), latamNoBR...).without("LATAM"),
		yes(
			"exclusion-also-listed",
			full,
			in("remote", "LATAM except Brazil", "Brazil"),
			latamNoBR...).without("LATAM"),
		yes("exclusion-beside-worldwide", full, in("remote", "LATAM except Brazil", "Worldwide"), worldNoBR...).
			without("LATAM", "worldwide"),
		yes("exclusion-two-countries", full, in("remote", "LATAM except Brazil; Chile"), latamNoBRCL...).
			without("LATAM"),
		yes("exclusion-worldwide-except-latam", full, in("remote", "Worldwide except LATAM"), worldNoLatam...).
			without("LATAM", "worldwide"),
		no("exclusion-no-base", full, in("remote", "except Brazil")),
		no("exclusion-no-base-beside-entry", full, in("remote", "Chile", "except Brazil")),
		no("exclusion-unresolved-base", full, in("remote", "Atlantis except Brazil")),
		no("exclusion-unresolved-base-beside-entry", full, in("remote", "Atlantis except Brazil", "Chile")),
		no("exclusion-nothing-left", full, in("remote", "Brazil except Brazil")),
		// Nothing after the exclusion word excludes nothing: the job gives its base.
		yes("exclusion-nothing-after-word", full, in("remote", "LATAM except"), latam...),
		no("exclusion-unresolved-part", full, in("remote", "LATAM, not sure")),
		no("exclusion-not-in", full, in("remote", "not in Brazil")),
		no("exclusion-second-word", full, in("remote", "LATAM except Brazil, not Chile")),
		no("exclusion-city-part", full, in("remote", "LATAM except São Paulo, Brazil")),
		no("missing-world-except-latam", noLatam, in("remote", "Worldwide except LATAM")).because("missing_region"),
		no("words-nothing-is-not-an-exclusion", full, in("remote", "LATAM nothing Brazil")).without("LATAM"),
	}
}

// twoLetters: a country name followed by two letters makes that text unknown, and it is recorded.
func twoLetters() []Case {
	return []Case{
		no("letters-comma", full, in("remote", "Lebanon, NH")).records("Lebanon, NH"),
		no("letters-slash", full, in("remote", "Lebanon / NH")).records("Lebanon / NH"),
		no("letters-dots", full, in("remote", "Lebanon, N.H.")).records("Lebanon, N.H."),
		no("letters-usa", full, in("remote", "Lebanon, NH, USA")).records("Lebanon, NH, USA"),
		yes("letters-beside-entry", full, in("remote", "Lebanon, NH", "Chile"), "CL").records("Lebanon, NH"),
		yes("letters-known-place", full, in("remote", "Canada, US"), "CA", "US"),
	}
}

// anywhere: "Anywhere" is worldwide, and worldwide beside a country in one comma text is unknown.
func anywhere() []Case {
	return []Case{
		yes("anywhere-alone", full, in("remote", "Anywhere"), world...),
		no("anywhere-missing", noWorld, in("remote", "Anywhere")).because("missing_region"),
		no("anywhere-comma-chile", full, in("remote", "Anywhere, Chile")),
		no("anywhere-worldwide-comma-chile", full, in("remote", "Worldwide, Chile")),
		no("anywhere-comma-chile-beside-entry", full, in("remote", "Anywhere, Chile", "Argentina")),
		yes("anywhere-slash-chile", full, in("remote", "Chile / Worldwide"), world...),
	}
}

// words: remote words and separators come from the data, as whole words.
func words() []Case {
	return []Case{
		yes("words-remoto-latam", full, in("remote", "Remoto - LATAM"), latam...),
		yes("words-remota-chile", full, in("remote", "Remota, Chile"), "CL").skips("Remota"),
		no("words-remoto-alone", full, in("remote", "Remoto")).skips("Remoto"),
		// A trailing separator with nothing after it is ignored: the answer of "Remote" (story1-4-remote-alone).
		no("words-remote-or-trailing", full, in("remote", "Remote or")).skips("Remote", "or", "Remote or"),
		yes("words-chile-o-argentina", full, in("remote", "Chile o Argentina"), argChile...),
		yes("words-chile-ou-argentina", full, in("remote", "Chile ou Argentina"), argChile...),
		yes("words-sao-paulo-brasil", full, in("remote", "São Paulo, Brasil"), "BR").skips("São Paulo", "Sã", "Paulo"),
		no("words-chile-e-argentina", full, in("remote", "Chile e Argentina")),
		// On data with no separator words, "o" and "ou" split nothing, so one part names no place; "or" still splits.
		no("words-no-o-chile-o-argentina", noSeps, in("remote", "Chile o Argentina")),
		no("words-no-ou-chile-ou-argentina", noSeps, in("remote", "Chile ou Argentina")),
		yes("words-no-o-or-stays-in-code", noSeps, in("remote", "Chile or Argentina"), argChile...),
		yes("words-alias-with-o", orAlias, in("remote", "Uno o Dos"), "CL"),
	}
}

// earlierFixes: inputs that earlier versions of the rules got wrong.
func earlierFixes() []Case {
	return []Case{
		yes("fix-remote-between", full, in("remote", "Chile or Remote or Argentina"), argChile...).skips("Remote"),
		no("fix-remote-or-latam-missing", noLatam, in("remote", "Chile or Remote or LATAM")).because("missing_region"),
		yes("fix-myanmar-burma", full, in("remote", "Myanmar (Burma)"), "MM").skips("Burma"),
		no("fix-remote-dot", full, in("remote", "Remote.")).skips("Remote", "Remote."),
		no("fix-hundred-percent-remote", full, in("remote", "100% remote")).skips("100%", "remote", "100% remote"),
		yes("fix-atlantis-and-exclusion", full, in("remote", "Atlantis", "LATAM except Brazil"), latamNoBR...).
			without("LATAM").records("Atlantis"),
		yes("fix-bracket-or", full, in("remote", "Chile (Remote or Hybrid)"), "CL"),
		no("fix-bracket-missing-latam", noLatam, in("remote", "Argentina; Remote [LATAM]")).because("missing_region"),
		no("fix-empty-brackets", full, in("remote", "Chi()le")),
		no("fix-remote-in-a-name", full, in("remote", "United Remote States")),
		no("fix-bracket-list-latam", full, in("remote", "LATAM (Brazil, Chile)")),
		no("fix-bracket-list-no-latam", noLatam, in("remote", "LATAM (Brazil, Chile)")),
		yes("fix-three-parts", full, in("remote", "Santiago, Chile, Argentina"), argChile...).records("Santiago"),
	}
}
