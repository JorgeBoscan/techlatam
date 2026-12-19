package source

import (
	"regexp"

	"github.com/JorgeBoscan/techlatam/internal/settings"
)

// BoardIDPattern is the pattern a board id must match on site, and false for a site that has none (a board, or an ATS
// whose ids are hosts). It is the one pattern Add and Discover use; the patterns themselves live in the settings
// package, which applies the same rule when it settles the admin's pending changes.
func BoardIDPattern(site string) (*regexp.Regexp, bool) { return settings.BoardIDPattern(site) }

// Addable says whether an admin may add or enable a company on site that the set does not hold: the site is of kind
// ats, does not name hosts in its company ids (company_hosts), and has a board id pattern. Anything else could put a
// host on the fetch allowlist.
func Addable(set *settings.Set, site string) bool { return set.Addable(site) }

// AddRule is the predicate (*settings.Set).WithOverlay takes: id is a valid board id on an addable site of set.
func AddRule(set *settings.Set) func(site, id string) bool { return set.AddRule() }
