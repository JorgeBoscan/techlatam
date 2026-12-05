package settings

import (
	"fmt"
	"slices"
)

// Item is one list element or map value with the layer that put it there.
type Item[T any] struct {
	Value T
	Layer Layer
}

// Scalar is a final single value. Set is false when no layer set it.
type Scalar[T any] struct {
	Value T
	Set   bool
	Layer Layer
}

// List is a final list. Set is true even when it is empty ("present and empty"
// is a value). Layer is the layer that last replaced the list; each item
// carries its own layer, so an item added by a company says "company" while
// one inherited from the job site says "job site".
type List[T comparable] struct {
	Items []Item[T]
	Set   bool
	Layer Layer
}

// Map is a final map, with the layer of each entry.
type Map[V any] struct {
	Items map[string]Item[V]
	Set   bool
	Layer Layer
}

// Effective is what applies to the jobs of one company on one job site: the
// global defaults, then the site entry, then the company entry, attribute by
// attribute (research R-5). It is a value; Resolve builds a new one each time.
type Effective struct {
	Site        string
	CompanyName string // empty when the company has no entry
	Words       Words

	Enabled                    Scalar[bool]
	SupportedCountries         List[string]
	ExcludedCountries          List[string]
	DefaultCountry             Scalar[string]
	RemoteWithoutPlace         Scalar[string]
	LocationCountry            Scalar[string]
	RemoteRegion               Scalar[string]
	UseSourceCountryCodes      Scalar[bool]
	Aliases                    Map[string]
	Regions                    Map[[]string]
	ExclusionWords             List[string]
	WorkModeMap                Map[string]
	DefaultWorkMode            Scalar[string]
	AllowedWorkModes           List[string]
	IncludeTitleKeywords       List[string]
	ExcludeTitleKeywords       List[string]
	ExcludeDescriptionKeywords List[string]
	ExcludeJobIDs              List[string]
	ExcludeDepartments         List[string]
	Languages                  List[string]
	MaxAgeDays                 Scalar[int]
	RedFlags                   List[RedFlag]
}

// layered is one layer's attributes, in the order they are applied.
type layered struct {
	layer Layer
	attrs *Attrs
}

// Values returns the items without their layers.
func (l List[T]) Values() []T {
	out := make([]T, len(l.Items))
	for i, it := range l.Items {
		out[i] = it.Value
	}
	return out
}

// IsEnabled is true unless some layer set enabled to false. enabled: false is
// final: once any layer sets it, no later layer turns it back on (spec FR-002
// exception). So a company's enabled: true does not turn a disabled job site
// back on for itself, and a site's true does not undo a global false.
func (e Effective) IsEnabled() bool { return !e.Enabled.Set || e.Enabled.Value }

// Resolve returns the settings for companyID's jobs on site. A company with no
// entry gets the job site's settings only. An unknown site is an error.
func (s *Set) Resolve(site, companyID string) (Effective, error) {
	st, ok := s.Sites[site]
	if !ok {
		return Effective{}, fmt.Errorf("settings: no job-site entry for %q", site)
	}
	layers := []layered{{LayerGlobal, &s.Global.Defaults}, {LayerSite, &st.Attrs}}
	name := ""
	if c, found := s.CompanyFor(site, companyID); found {
		layers = append(layers, layered{LayerCompany, &c.Attrs})
		name = c.Name
	}
	e := resolveLayers(layers)
	e.Site, e.CompanyName, e.Words = site, name, s.Global.Words
	return e, nil
}

// resolveLayers lays each layer over the one before it.
func resolveLayers(layers []layered) Effective {
	var e Effective
	for _, l := range layers {
		e.apply(l.layer, l.attrs)
	}
	return e
}

// apply lays one layer's attributes over e: a present X replaces, an add_X
// appends to what is there, an absent attribute changes nothing. The one
// exception is enabled: enabled: false is final: once any layer sets it, no
// later layer turns it back on (spec FR-002 exception).
func (e *Effective) apply(l Layer, a *Attrs) {
	if e.IsEnabled() { // a false already set is final: skip later layers
		setScalar(&e.Enabled, l, a.Enabled)
	}
	setScalar(&e.DefaultCountry, l, a.DefaultCountry)
	setScalar(&e.RemoteWithoutPlace, l, a.RemoteWithoutPlace)
	setScalar(&e.LocationCountry, l, a.LocationCountry)
	setScalar(&e.RemoteRegion, l, a.RemoteRegion)
	setScalar(&e.UseSourceCountryCodes, l, a.UseSourceCountryCodes)
	setScalar(&e.DefaultWorkMode, l, a.DefaultWorkMode)
	setScalar(&e.MaxAgeDays, l, a.MaxAgeDays)
	setMap(&e.Aliases, l, a.Aliases, a.AddAliases)
	setMap(&e.Regions, l, a.Regions, a.AddRegions)
	setMap(&e.WorkModeMap, l, a.WorkModeMap, a.AddWorkModeMap)
	setList(&e.SupportedCountries, l, a.SupportedCountries, a.AddSupportedCountries)
	setList(&e.ExcludedCountries, l, a.ExcludedCountries, a.AddExcludedCountries)
	setList(&e.ExclusionWords, l, a.ExclusionWords, a.AddExclusionWords)
	setList(&e.AllowedWorkModes, l, a.AllowedWorkModes, a.AddAllowedWorkModes)
	setList(&e.IncludeTitleKeywords, l, a.IncludeTitleKeywords, a.AddIncludeTitleKeywords)
	setList(&e.ExcludeTitleKeywords, l, a.ExcludeTitleKeywords, a.AddExcludeTitleKeywords)
	setList(&e.ExcludeDescriptionKeywords, l, a.ExcludeDescriptionKeywords, a.AddExcludeDescriptionKeywords)
	setList(&e.ExcludeJobIDs, l, a.ExcludeJobIDs, a.AddExcludeJobIDs)
	setList(&e.ExcludeDepartments, l, a.ExcludeDepartments, a.AddExcludeDepartments)
	setList(&e.Languages, l, a.Languages, a.AddLanguages)
	setList(&e.RedFlags, l, nil, a.AddRedFlags)
}

func setScalar[T any](dst *Scalar[T], l Layer, v *T) {
	if v != nil {
		*dst = Scalar[T]{Value: *v, Set: true, Layer: l}
	}
}

// setList replaces dst with x when x is present (even empty), then appends add,
// skipping items already there so each keeps its first layer.
func setList[T comparable](dst *List[T], l Layer, x, add *[]T) {
	if x != nil {
		*dst = List[T]{Items: appendNew(nil, *x, l), Set: true, Layer: l}
	}
	if add == nil {
		return
	}
	if !dst.Set {
		dst.Layer = l
	}
	dst.Set = true
	dst.Items = appendNew(dst.Items, *add, l)
}

func appendNew[T comparable](items []Item[T], vs []T, l Layer) []Item[T] {
	for _, v := range vs {
		if !slices.ContainsFunc(items, func(it Item[T]) bool { return it.Value == v }) {
			items = append(items, Item[T]{v, l})
		}
	}
	return items
}

// setMap is setList for maps; an added key already there takes the higher layer's value and layer.
func setMap[V any](dst *Map[V], l Layer, x, add *map[string]V) {
	if x != nil {
		*dst = Map[V]{Items: map[string]Item[V]{}, Set: true, Layer: l}
		for k, v := range *x {
			dst.Items[k] = Item[V]{v, l}
		}
	}
	if add == nil {
		return
	}
	if !dst.Set {
		dst.Items, dst.Layer = map[string]Item[V]{}, l
	}
	dst.Set = true
	for k, v := range *add {
		dst.Items[k] = Item[V]{v, l}
	}
}
