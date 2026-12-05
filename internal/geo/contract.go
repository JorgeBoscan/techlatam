package geo

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Eligibility statuses and the one reason Decide adds itself.
const (
	StatusEligible   = "eligible"
	StatusRestricted = "restricted"
	StatusUnknown    = "unknown"

	ReasonInvalidResult = "invalid_result"
	reasonRedFlag       = "red_flag:"

	// Limits of eligibility.v1.
	maxCountries  = 300
	maxRegions    = 1000
	maxReasons    = 20100
	maxRegionName = 100

	// Limits of tz_window, in hours from UTC.
	minUTCOffset = -12
	maxUTCOffset = 14
)

var (
	countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)
	flagIDPattern  = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
	reasonPattern  = regexp.MustCompile(
		`^(place|region|unresolved_place|no_place|remote_without_place|default_country|exclusion|missing_region|` +
			`invalid_result|red_flag:[a-z0-9_-]{1,64})$`,
	)
	workModes = []string{"remote", "hybrid", "onsite", StatusUnknown}

	// Unknown is the safe evaluator: it never says where a job can be done from. geo.Current returns it until
	// the rules (rules.go, WP05) register themselves.
	Unknown = Evaluator{Version: "unknown/1", Evaluate: evaluateUnknown}

	// current is the evaluator Current returns. rules.go sets it in init.
	current = Unknown
)

// Input is what an evaluator sees: the places a source sent, its country codes and the work mode. Red flags
// are not part of it: Decide handles them before the evaluator is called.
type Input struct {
	Locations    []string
	CountryCodes []string
	WorkMode     string
	// Settings are the choices of the job's site or company; nil means none.
	Settings *Settings
	// TZWindow and Authorization are facts the parser read from the text. Decide records them on the result
	// whatever its status; they never change it.
	TZWindow      *TZWindow
	Authorization []string
}

// TZWindow is a range of UTC offsets, in hours, a job asks its worker to overlap with.
type TZWindow struct {
	MinUTCOffset float64 `json:"min_utc_offset"`
	MaxUTCOffset float64 `json:"max_utc_offset"`
}

// Eligibility is the stored result (schemas/eligibility.v1.json).
type Eligibility struct {
	Countries []string `json:"countries"`
	Regions   []string `json:"regions"`
	WorkMode  string   `json:"work_mode"`
	Status    string   `json:"status"`
	Reasons   []string `json:"reasons"`
	// TZWindow and AuthorizationRequired are requirements the posting states; they are left out when it states
	// none, and they never change the status.
	TZWindow              *TZWindow `json:"tz_window,omitempty"`
	AuthorizationRequired []string  `json:"authorization_required,omitempty"`
}

// Result is an eligibility plus the places that could not be resolved, which are counted but not stored with it.
type Result struct {
	Eligibility
	Unresolved []string
}

// Evaluator decides eligibility from places. Callers compare evaluators by Version.
type Evaluator struct {
	Version  string
	Evaluate func(*Gazetteer, Input) Result
}

func evaluateUnknown(*Gazetteer, Input) Result {
	return Result{Eligibility: Eligibility{Status: StatusUnknown}}
}

// Current returns the evaluator callers use: Unknown until rules.go registers the real one.
func Current() Evaluator { return current }

// Decide is the only entry point callers use. A red flag always gives restricted, with no countries and no
// regions, and the evaluator is not called, so it cannot undo that. Without red flags the evaluator's answer
// is passed on only if it fits eligibility.v1 and the status rules (restricted, an eligible result with no
// country, or a result with countries but not eligible); otherwise the job is unknown with reason
// invalid_result. The work mode is always the input's. A zero Evaluator means Unknown. The time-zone window and the
// work-authorization countries of the input are recorded on every result, restricted included, and never change it.
func Decide(g *Gazetteer, e Evaluator, in Input, redFlagIDs []string) Result {
	res := decide(g, e, in, redFlagIDs)
	res.TZWindow, res.AuthorizationRequired = validTZWindow(in.TZWindow), validAuthorization(in.Authorization)
	return res
}

func decide(g *Gazetteer, e Evaluator, in Input, redFlagIDs []string) Result {
	if in.Settings != nil {
		g = g.With(*in.Settings)
		if in.Settings.IgnoreSourceCountryCodes {
			in.CountryCodes = nil
		}
	}
	mode, modeOK := cleanMode(in.WorkMode)
	if len(redFlagIDs) > 0 {
		return restricted(mode, redFlagIDs)
	}
	if !modeOK {
		return invalid(mode)
	}
	if e.Evaluate == nil {
		e = Unknown
	}
	res, ok := clean(e.Evaluate(g, in), mode)
	if !ok {
		return invalid(mode)
	}
	return res
}

// validTZWindow is the window when it fits eligibility.v1 (offsets within the limits, min not above max), else nil.
func validTZWindow(w *TZWindow) *TZWindow {
	if w == nil || w.MinUTCOffset > w.MaxUTCOffset || w.MinUTCOffset < minUTCOffset || w.MaxUTCOffset > maxUTCOffset {
		return nil
	}
	out := *w
	return &out
}

// validAuthorization is the countries sorted and unique, without any that is not an ISO 3166 alpha-2 code. A list
// with none left is nil, so that it is left out of the JSON.
func validAuthorization(countries []string) []string {
	out := unique(
		slices.DeleteFunc(slices.Clone(countries), func(c string) bool { return !countryPattern.MatchString(c) }),
	)
	if len(out) == 0 {
		return nil
	}
	return out
}

// cleanMode returns the work mode to store, and whether the input's was usable. Empty becomes unknown.
func cleanMode(mode string) (string, bool) {
	switch {
	case mode == "":
		return StatusUnknown, true
	case slices.Contains(workModes, mode):
		return mode, true
	}
	return StatusUnknown, false
}

func restricted(mode string, flagIDs []string) Result {
	reasons := []string{}
	for _, id := range flagIDs {
		if flagIDPattern.MatchString(id) {
			reasons = append(reasons, reasonRedFlag+id)
		}
	}
	reasons = unique(reasons)
	if len(reasons) > maxReasons {
		reasons = reasons[:maxReasons]
	}
	return Result{Eligibility: Eligibility{
		Countries: []string{}, Regions: []string{}, WorkMode: mode, Status: StatusRestricted, Reasons: reasons,
	}, Unresolved: []string{}}
}

func invalid(mode string) Result {
	return Result{Eligibility: Eligibility{
		Countries: []string{}, Regions: []string{}, WorkMode: mode, Status: StatusUnknown,
		Reasons: []string{ReasonInvalidResult},
	}, Unresolved: []string{}}
}

// clean checks an evaluator's result, sorts its lists and removes duplicates. It reports false for a result
// that does not fit.
func clean(r Result, mode string) (Result, bool) {
	countries, ok1 := list(r.Countries, maxCountries, countryPattern.MatchString)
	regions, ok2 := list(r.Regions, maxRegions, validRegionName)
	reasons, ok3 := list(r.Reasons, maxReasons, validReason)
	unresolved, ok4 := list(r.Unresolved, math.MaxInt, utf8.ValidString) // not stored, but it is counted and logged
	statusOK := r.Status == StatusUnknown && len(countries)+len(regions) == 0 ||
		r.Status == StatusEligible && len(countries) > 0
	if !ok1 || !ok2 || !ok3 || !ok4 || !statusOK {
		return Result{}, false
	}
	return Result{
		Eligibility: Eligibility{
			Countries: countries, Regions: regions, WorkMode: mode, Status: r.Status, Reasons: reasons,
		},
		Unresolved: unresolved,
	}, true
}

// list returns a sorted copy without duplicates, never nil, and whether every item is valid and the list is
// short enough.
func list(items []string, limit int, valid func(string) bool) ([]string, bool) {
	out := unique(items)
	return out, len(out) <= limit && slices.IndexFunc(out, func(s string) bool { return !valid(s) }) < 0
}

func unique(items []string) []string {
	out := append([]string{}, items...)
	slices.Sort(out)
	return slices.Compact(out)
}

func validRegionName(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 1 && n <= maxRegionName && utf8.ValidString(name)
}

func validReason(reason string) bool {
	return reasonPattern.MatchString(reason) && !strings.HasPrefix(reason, reasonRedFlag)
}
