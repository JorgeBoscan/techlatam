# Contract: source adapter

**Mission**: v0-02-ingestion-01M8P616 | Implements ARCHITECTURE §6.1

This mission adds no HTTP endpoint and changes no `api/openapi.yaml` operation — ingestion is a batch job. The interfaces it does define are this adapter contract and the curated data file in [`sources-limits.md`](../kitty-specs/v0-02-ingestion-01M8P616/contracts/sources-limits.md).

## Interface

```go
// Source lists the postings a single board publishes right now.
// An implementation translates one source's reply and does nothing else:
// no database access, no interpretation, no decision about visibility.
type Source interface {
    // Name is the source key used in jobs.source and source_runs.source:
    // "greenhouse", "lever", "ashby" or "getonbrd".
    Name() string

    // List returns every posting currently published at target.
    //
    // target is deliberately not called "board": spec.md's Domain Language
    // reserves "ATS board" for a company's board identifier and "job board"
    // for a multi-employer site, and warns against the bare word. For an
    // applicant tracking system, target is the company's board identifier;
    // for a job board, target identifies the page to fetch.
    List(ctx context.Context, target string) ([]RawJob, []Rejection, error)
}
```

**Return arity.** The signature carries rejections as a second return value rather than folding them into the error. ARCHITECTURE §6.1 and an earlier draft of this contract both showed `([]RawJob, error)`; T021 authorised "a result type (or a second return) letting an adapter report postings **and** rejections from one reply", and WP04 took the second-return option as the smaller diff. The reason the arity matters: a posting with no usable link must be *counted and explained* (FR-025), and an error return would discard the postings that did parse, while folding rejections into the error would make "three good postings and one bad" indistinguishable from a failed reply — which is the distinction the whole miss ladder rests on. WP11 updates ARCHITECTURE §6.1 to match.

## Obligations on an implementation

1. **Translate only.** No write of any kind. No `internal/store` import. An adapter that needs the database is misplaced logic.
2. **Interpret nothing.** Copy structural fields through. Do not derive seniority, role, skills, salary, work mode, eligibility or any score, and do not convert a currency (C-002, C-003, FR-027).
3. **Request nothing but your own source.** The client is supplied; an adapter never constructs its own, never changes its limits, and never requests a URL found inside a posting (C-005, FR-024).
4. **Return a usable link or reject the posting.** A posting with no link is returned as a rejection with a reason, not silently dropped (FR-025).
5. **Carry attribution.** Populate the fields the `source.v1` object needs, including the per-source credit wording its terms require — "Get on Board" beside each board posting, linking to the board's page (FR-007, C-007).
6. **Treat the reply as untrusted.** Length-limit the title, leave the description to the orchestrator's excerpt step, and never put source text anywhere but a data field (FR-022).
7. **Fail, do not improvise.** A malformed or truncated reply is an error, never an empty list — an empty list establishes absence and would close that source's postings (FR-014).

## `RawJob`

| Field | Meaning | Required |
|---|---|---|
| `SourceKey` | the adapter's `Name()` | yes |
| `ExternalID` | the source's own identifier | no |
| `URL` | the posting's link; the identity of a posting | yes |
| `Title` | as published | yes |
| `RawDescription` | the description as returned, HTML or text; never stored as-is | no |
| `PostedAt` | the source's published date; zero when it states none | no |
| `EmployerName` | board sources only, for the `discovered` company (D-1) | board only |
| `EmployerID` | board sources only: the source's own employer id, an opaque string a settings company entry matches (v0-09); never derived from the name | board only |
| `Attribution` | the fields the `source.v1` object needs, including credit wording | yes |

**`Attribution` must be non-empty for every source kind.** `source.v1`'s `attribution` is required with `minLength: 1`, and PRD §8.2 requires disclosure "for company job boards and job boards alike" — so an ATS posting owes credit wording too, even with no contractual phrasing imposed. The settled form is `"via <Publisher>"` (`"via Greenhouse"`); a board source carries its terms-mandated wording from `sources/limits.yaml` instead. An adapter may leave `Credit` empty only because WP08 T044 supplies it when it builds the stored object.

**`Attribution.Name` is the publisher — the source, not the employer.** `schemas/source.v1.json` defines `name` as "Publisher name (e.g. \"Greenhouse\", \"Himalayas\")" and ARCHITECTURE §11's ATS example is `"name": "Greenhouse"`. The employer is carried by `jobs.company_id` (ATS sources) or `RawJob.EmployerName` (board sources), never by the attribution block. C-009 forbids redefining `source.v1`, so this is settled by v0-01's schema rather than by an adapter's convenience.

## Error expectations

| Situation | Adapter returns |
|---|---|
| Source answers an empty list | empty slice, `nil` error — a genuine "publishes nothing today" (FR-002, scenario 6) |
| Malformed, truncated or unparseable reply | `error` — never an empty slice |
| HTTP 429 | the client has already waited and retried within the configured bounds; the adapter returns the error only after those are exhausted (FR-021) |
| Unknown or dead target (a wrong board identifier, a page that does not exist) | `error` naming the source and the target |
| Request exceeds its timeout | the client's error, propagated unchanged (NFR-008) |

## Contract tests

Each adapter is tested against recorded replies in `internal/source/testdata/`, served by `httptest`, with outbound network blocked (NFR-010):

- every posting in a fixture becomes exactly one `RawJob`, with the correct link target for its source type;
- a fixture with a posting repeated inside one reply yields one `RawJob`;
- a malformed fixture yields an error, not an empty slice;
- a fixture whose posting has no link yields a rejection with a reason;
- a job-board fixture yields the board's own page as the link and the required credit wording in the attribution;
- an attempt to request a host outside the configured set fails, and the same request to the configured host succeeds.
