// Package normalize's deduplication rule (FR-026, PRD §8.2, ARCHITECTURE
// §6.2) is [MAINTAINER] work (C-011, AGENTS.md "Maintainer-written
// tasks"): matching, canonicalisation and any similarity function are
// the maintainer's to write by hand. This file states the rule as four
// complete, table-driven cases and skips every one of them with
// t.Skip -- never a build tag, never a second test target -- so the
// cases are listed, as skipped, in every ordinary `gotestsum` run
// (research.md D-7) rather than silently absent.
//
// These skips are DELIBERATE. Do not delete them to "tidy" the suite,
// and do not mark one passing without implementing the rule it states:
// turning a case live means implementing the dedup rule and deleting
// that one t.Skip line, never deleting the case itself.
//
// The rule these cases state (PRD §8.2, ARCHITECTURE §6.2): the same
// posting reachable from a company's own board and from a job board is
// shown once, preferring the company's own posting; the board's
// appearance is recorded as a second place it was seen. Secondary
// matching (when the canonical posting URL itself does not already
// identify two postings as the same one) is on normalised company +
// title + location: lowercased, accents stripped, and a suffix such as
// "(LATAM)" or "- Remote" removed from the title before comparing.
package normalize_test

import "testing"

// posting is this test file's own minimal shape for one collected job --
// internal/normalize has no type yet, since it has no implementation.
// Only the fields the dedup rule's secondary match (company + title +
// location) and its "which source" bookkeeping need are here.
type posting struct {
	source   string // "greenhouse", "lever", "ashby" (company's own board) or "getonbrd" (job board)
	company  string
	title    string
	location string
	url      string
}

// seenAt names a further place a deduplicated posting was also seen --
// PRD §8.2's "record the board's appearance as a second place it was
// seen", carried on the surviving posting rather than discarded.
type seenAt struct {
	source string
	url    string
}

// survivor is one posting that remains after deduplication, together
// with every further place (if any) it was also seen.
type survivor struct {
	posting    posting
	alsoSeenAt []seenAt
}

// dedupCase is one complete case: the postings collection produced this
// run, the postings deduplication must produce, and the message the
// case skips with. expected's length is the assertion that matters most
// for case 4 (the anti-vacuity guard): an implementation that collapses
// everything can never produce two survivors from two inputs.
type dedupCase struct {
	name     string
	rule     string // the rule this case waits on, named in its skip message
	input    []posting
	expected []survivor
}

func dedupCases() []dedupCase {
	return []dedupCase{
		{
			name: "same posting at company board and job board collapses to the company's own",
			rule: "prefer the company's own posting over the same one reachable via a job board (PRD §8.2)",
			input: []posting{
				{
					source: "greenhouse", company: "Acme", title: "Backend Engineer",
					location: "Remote - LATAM", url: "https://job-boards.greenhouse.io/acme/jobs/111",
				},
				{
					source: "getonbrd", company: "Acme", title: "Backend Engineer",
					location: "LATAM", url: "https://www.getonbrd.com/jobs/acme-backend-engineer",
				},
			},
			expected: []survivor{
				{
					posting: posting{
						source: "greenhouse", company: "Acme", title: "Backend Engineer",
						location: "Remote - LATAM", url: "https://job-boards.greenhouse.io/acme/jobs/111",
					},
					alsoSeenAt: []seenAt{
						{source: "getonbrd", url: "https://www.getonbrd.com/jobs/acme-backend-engineer"},
					},
				},
			},
		},
		{
			name: "same role, same company, titles differ only by case or accents, collapses to one",
			rule: "match on normalised (lowercased, accents stripped) fields, not exact equality (ARCHITECTURE §6.2)",
			input: []posting{
				{
					source: "greenhouse", company: "Acme", title: "Ingeniero de Backend",
					location: "Bogotá, Colombia", url: "https://job-boards.greenhouse.io/acme/jobs/222",
				},
				{
					source: "getonbrd", company: "ACME", title: "INGENIERO DE BACKEND",
					location: "BOGOTA, COLOMBIA", url: "https://www.getonbrd.com/jobs/acme-ingeniero-backend",
				},
			},
			expected: []survivor{
				{
					posting: posting{
						source: "greenhouse", company: "Acme", title: "Ingeniero de Backend",
						location: "Bogotá, Colombia", url: "https://job-boards.greenhouse.io/acme/jobs/222",
					},
					alsoSeenAt: []seenAt{
						{source: "getonbrd", url: "https://www.getonbrd.com/jobs/acme-ingeniero-backend"},
					},
				},
			},
		},
		{
			name: "same role, title differs only by a suffix like \"(LATAM)\" or \"- Remote\", collapses to one",
			rule: "strip a trailing suffix like \"(LATAM)\" or \"- Remote\" before matching (ARCHITECTURE §6.2)",
			input: []posting{
				{
					source: "lever", company: "Acme", title: "Backend Engineer (LATAM)",
					location: "Remote", url: "https://jobs.lever.co/acme/333",
				},
				{
					source: "getonbrd", company: "Acme", title: "Backend Engineer - Remote",
					location: "Remote", url: "https://www.getonbrd.com/jobs/acme-backend-engineer-remote",
				},
			},
			expected: []survivor{
				{
					posting: posting{
						source: "lever", company: "Acme", title: "Backend Engineer (LATAM)",
						location: "Remote", url: "https://jobs.lever.co/acme/333",
					},
					alsoSeenAt: []seenAt{
						{source: "getonbrd", url: "https://www.getonbrd.com/jobs/acme-backend-engineer-remote"},
					},
				},
			},
		},
		{
			// The anti-vacuity guard (research.md D-7): an implementation
			// that collapses everything with a similar title -- or that
			// never actually compares location, or company -- must fail
			// this case, because its two inputs are genuinely different
			// postings. Do not "simplify" this case away; it is the one
			// thing standing between "deduplication" and "delete half the
			// jobs that look alike".
			name: "two genuinely different postings at one company with similar titles stay two",
			rule: "anti-vacuity: a similar title alone never merges two postings (ARCHITECTURE §6.2, FR-026)",
			input: []posting{
				{
					source: "greenhouse", company: "Acme", title: "Backend Engineer",
					location: "Remote - LATAM", url: "https://job-boards.greenhouse.io/acme/jobs/444",
				},
				{
					source: "greenhouse", company: "Acme", title: "Backend Engineering Manager",
					location: "Bogotá, Colombia", url: "https://job-boards.greenhouse.io/acme/jobs/555",
				},
			},
			expected: []survivor{
				{posting: posting{
					source: "greenhouse", company: "Acme", title: "Backend Engineer",
					location: "Remote - LATAM", url: "https://job-boards.greenhouse.io/acme/jobs/444",
				}},
				{posting: posting{
					source: "greenhouse", company: "Acme", title: "Backend Engineering Manager",
					location: "Bogotá, Colombia", url: "https://job-boards.greenhouse.io/acme/jobs/555",
				}},
			},
		},
	}
}

// TestDedup_PendingMaintainerRule lists every case above as skipped,
// naming the rule it waits on. Each case's input and expected survivors
// are already complete, written-out data (T069 step 2): turning one live
// is implementing the dedup rule and deleting that case's t.Skip line,
// never inventing what the case should have expected.
func TestDedup_PendingMaintainerRule(t *testing.T) {
	for _, c := range dedupCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Skip("[MAINTAINER] cross-source deduplication not implemented: " + c.rule)

			// Nothing below this line ever runs: this package has no
			// implementation to call (internal/normalize is empty by
			// design -- see doc.go), and this test file adds none. c's
			// input and expected fields already carry everything a real
			// assertion needs; writing one is the maintainer's job
			// alongside the implementation itself.
			_ = c.input
			_ = c.expected
		})
	}
}
