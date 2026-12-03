// The source list is DATA, not copy (T039): adding or removing a source
// is an edit to this one array, with no component and no translation
// touched. That is only true because the only per-source value here is
// the name — the type label and the crediting sentence come from `kind`,
// so the three locale files carry two sentences instead of one per
// source (`content.json`'s `sources.kinds.*`).
//
// Every entry is from PRD §8.1 ("Allowed sources") and nothing else.
// §8.4's sources (not used until terms are confirmed) and §8.5's
// not-used list are deliberately absent: presenting either as a source
// we read would be a public claim that does not match the product.
// Compare this file with §8.1 directly — that is the whole point of
// keeping it in one place, and `page.test.tsx` asserts the rendered
// table equals it.
//
// NO LOGOS, ever. ARCHITECTURE §12 and PRD §8.3: a board's logo needs
// its permission, and Remote OK's terms forbid its logo outright. Names
// only. Do not add an `logo` field here.
//
// NO OUTBOUND LINKS to the boards either, which is a change from the
// design's intent and worth knowing before "fixing" it: the public
// pages are scanned by `web/scripts/check-fixture-leakage.ts` (WP09),
// which fails the build on any configured source host appearing in the
// exported HTML — a board host on a public page is indistinguishable,
// to that check, from a leaked job link. PRD §8.2's "link to the page
// the job came from" is a per-job obligation that the signed-in job
// views carry (WP15's source badge); it is not a requirement on this
// page. Recorded in docs/DECISIONS.md.

/** "ats" = a company's own job board; "board" = a job board. Maps to `sources.kinds.*` in content.json. */
export type SourceKind = "ats" | "board";

export interface JobSource {
  readonly name: string;
  readonly kind: SourceKind;
}

export const JOB_SOURCES: readonly JobSource[] = [
  { name: "Greenhouse", kind: "ats" },
  { name: "Lever", kind: "ats" },
  { name: "Ashby", kind: "ats" },
  { name: "Recruitee", kind: "ats" },
  { name: "Personio", kind: "ats" },
  { name: "Workable", kind: "ats" },
  { name: "Pinpoint", kind: "ats" },
  { name: "Get on Board", kind: "board" },
  { name: "Himalayas", kind: "board" },
  { name: "Remote OK", kind: "board" },
  { name: "Jobicy", kind: "board" },
  { name: "Arbeitnow", kind: "board" },
];
