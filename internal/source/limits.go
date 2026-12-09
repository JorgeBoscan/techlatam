package source

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// Rate is a requests-per-interval rate limit.
type Rate struct {
	Requests int
	Per      time.Duration
}

// RunLimits are the run-wide bounds every source task respects
// (contracts/sources-limits.md).
type RunLimits struct {
	GlobalConcurrency  int
	PerHostConcurrency int
	RequestTimeout     time.Duration
	TaskTimeout        time.Duration
	MaxAttempts        int
	ExcerptMaxChars    int
	UserAgentContact   string
}

// SourceLimit is one configured source's limits. Attribution is empty for
// an ats source; a board source always has one (PRD §8.3).
type SourceLimit struct {
	Key  string
	Kind string
	Host string
	// CompanyHosts are the hosts of the site's enabled companies, for a site
	// whose company ids are hosts (company_hosts); nil for any other site.
	CompanyHosts []string
	Rate         Rate
	// Concurrency caps requests in flight to each of the site's hosts; 0
	// means the run's per-host cap, which also bounds any value.
	Concurrency int
	// MaxPages, for a board, walks only its newest MaxPages pages and treats
	// them as the whole board; 0 means every page.
	MaxPages    int
	Attribution string
	Enabled     bool
}

// Limits is the read-only result of LimitsFrom: the run-wide bounds plus one
// SourceLimit per job-site entry of the settings set, sorted by key. Nothing
// mutates it after LimitsFrom returns -- there is no setter, Sources returns a
// copy, and every field is a value type, so a caller cannot reach back into the
// loaded data and change it mid-run.
//
// A fixed order (rather than ranging a map) because two downstream consumers
// derive a non-hardcoded list from it: the SSRF allowlist (every enabled
// source's host) and the per-run records (one row per enabled source, written
// before any task runs). Both would otherwise need to hardcode the source keys,
// against AGENTS.md's "no hardcoded lists" rule.
type Limits struct {
	Run     RunLimits
	sources []SourceLimit
	index   map[string]int
}

// limitsValidator accumulates every problem LimitsFrom finds instead of
// stopping at the first, mirroring internal/config's validator.
type limitsValidator struct {
	errs []string
}

// Lookup returns the configured limit for key and whether that key is
// configured at all. A disabled source is still found, with its
// SourceLimit.Enabled set to false -- never silently promoted to enabled
// and never reported as absent (contracts/sources-limits.md "Loader
// obligations").
func (l Limits) Lookup(key string) (SourceLimit, bool) {
	i, ok := l.index[key]
	if !ok {
		return SourceLimit{}, false
	}
	return l.sources[i], true
}

// Sources returns every configured source's limit, sorted by key
// -- including a disabled one, with its
// Enabled field set to false, so a caller can still account for it (e.g.
// WP09's "every enabled source has a row, including one that never
// answered" needs to see every source to filter, not just the enabled
// ones). The slice is a copy: mutating it never reaches the loaded data.
func (l Limits) Sources() []SourceLimit {
	out := make([]SourceLimit, len(l.sources))
	copy(out, l.sources)
	return out
}

// LimitsFrom reads the limits out of a settings set: the run block of the
// global file and one SourceLimit per job-site entry, Enabled being the entry's
// effective enabled attribute (true when absent). It applies the rules a schema
// cannot express and reports every problem found, not just the first. The
// per-field rules (bounds, hosts, attribution on a board) are the settings
// schemas' job and have already stopped a set that breaks them. A nil set or a
// set with no job site is an error, never an empty Limits a caller could
// mistake for "no limits".
func LimitsFrom(set *settings.Set) (Limits, error) {
	if set == nil {
		return Limits{}, errors.New("source limits: no settings set")
	}
	v := &limitsValidator{}
	run := runFrom(set.Global.Run)
	sources, index := sourcesFrom(set, v)
	if len(sources) == 0 {
		v.add("the set has no job site")
	}
	checkConcurrency(run, v)
	checkTimeouts(run, v)

	if len(v.errs) > 0 {
		return Limits{}, fmt.Errorf("source limits: %s", strings.Join(v.errs, "; "))
	}
	return Limits{Run: run, sources: sources, index: index}, nil
}

func (v *limitsValidator) add(format string, args ...any) {
	v.errs = append(v.errs, fmt.Sprintf(format, args...))
}

func runFrom(r settings.Run) RunLimits {
	return RunLimits{
		GlobalConcurrency:  r.GlobalConcurrency,
		PerHostConcurrency: r.PerHostConcurrency,
		RequestTimeout:     r.RequestTimeout,
		TaskTimeout:        r.TaskTimeout,
		MaxAttempts:        r.MaxAttempts,
		ExcerptMaxChars:    r.ExcerptMaxChars,
		UserAgentContact:   r.UserAgentContact,
	}
}

// sourcesFrom converts each job-site entry in key order. A host that is not a
// bare hostname is the schema pattern's job alone: it is strictly the stricter of
// the two checks a Go-side re-check could offer.
func sourcesFrom(set *settings.Set, v *limitsValidator) ([]SourceLimit, map[string]int) {
	keys := slices.Sorted(maps.Keys(set.Sites))
	sources := make([]SourceLimit, 0, len(keys))
	index := make(map[string]int, len(keys))
	for _, key := range keys {
		site := set.Sites[key]
		eff, err := set.Resolve(key, "")
		if err != nil {
			v.add("sources[%s]: %v", key, err)
			continue
		}
		index[key] = len(sources)
		sources = append(sources, SourceLimit{
			Key:          key,
			Kind:         site.Kind,
			Host:         site.Host,
			CompanyHosts: companyHosts(set, key, site.CompanyHosts),
			Rate:         Rate{Requests: site.Rate.Requests, Per: site.Rate.Per},
			Concurrency:  site.Concurrency,
			MaxPages:     site.MaxPages,
			Attribution:  site.Attribution,
			Enabled:      eff.IsEnabled(),
		})
	}
	return sources, index
}

// companyHosts lists the hosts of key's enabled companies when their ids name
// one: the id up to its first "/" (a Workday id goes on with the site name).
// The company schema holds that part to a bare hostname, so it is fixed by
// configuration, never by a request or a reply.
func companyHosts(set *settings.Set, key string, enabled bool) []string {
	if !enabled {
		return nil
	}
	var hosts []string
	for _, t := range set.Targets(key) {
		host, _, _ := strings.Cut(t.ID, "/")
		hosts = append(hosts, host)
	}
	return hosts
}

// checkConcurrency rejects a per-host cap above the global one, which
// would be meaningless and signals a mistake.
func checkConcurrency(run RunLimits, v *limitsValidator) {
	if run.PerHostConcurrency > run.GlobalConcurrency {
		v.add("run.per_host_concurrency (%d) must not exceed run.global_concurrency (%d)",
			run.PerHostConcurrency, run.GlobalConcurrency)
	}
}

// checkTimeouts rejects a request timeout that could outlive its task.
func checkTimeouts(run RunLimits, v *limitsValidator) {
	if run.RequestTimeout > run.TaskTimeout {
		v.add("run.request_timeout (%s) must not exceed run.task_timeout (%s)",
			run.RequestTimeout, run.TaskTimeout)
	}
}
