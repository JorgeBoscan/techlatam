// Package source holds the company ATS adapters: Greenhouse, Lever, Ashby,
// Recruitee, Personio, Workable, Pinpoint and getonbrd.
// See docs/ARCHITECTURE.md §6.1. Only the sources PRD §8 allows; never
// scraping, LinkedIn or an authenticated site.
//
// An adapter (docs/source-adapter-contract.md) translates one source's reply
// into RawJob values and nothing else: no database write, no
// interpretation of any field (seniority, role, skills, eligibility or
// currency): the places, work mode, salary and extra text a source sends
// are copied into RawJob.Facts as sent. No request beyond its own
// configured source -- the *Client it receives (see client.go) is the
// only way out to the network, and it is supplied, never constructed.
// Greenhouse and Lever are implemented here (this mission); Ashby and
// getonbrd follow in the next work package of the same mission.
package source
