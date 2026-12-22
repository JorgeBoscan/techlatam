# 0003. No AI in ingestion or parsing

Status: Accepted. Decided 2026-11-27 (two DECISIONS rows of that date); recorded 2026-12-22 (written after the decision, see [README](README.md)).

## Context

Every job passes through ingestion, parsing, eligibility and ranking before a user sees it. The service must cost at most US$10 a month ([PRD §4](../PRD.md)). A language model on every posting would put a per-job charge on the daily run, and its answers could differ from one run to the next.

PRD principle 4 is "Explainable, not magic: every score shows why" ([PRD §3](../PRD.md)).

## Options

The record names no other option in detail. It gives these reasons:

- **Deterministic rules for parsing, eligibility and ranking.** "Explainable, testable, no AI cost" (DECISIONS 2026-11-27, "Deterministic parsing, eligibility and ranking"). Chosen.
- **AI in the pipeline or in MCP tools.** Rejected for cost: "MCP-first; no server-side AI except F12" keeps cost near zero because "the user's own AI does the reasoning" (DECISIONS 2026-11-27).

## Decision

Parsing, eligibility and ranking are deterministic. There is no AI call in ingestion, parsing, eligibility or any MCP tool. AI exists only in the monthly AI run (F12) and CV tailoring (F22), both on the website, each behind per-user and global caps ([PRD §4](../PRD.md); [ARCHITECTURE §14](../ARCHITECTURE.md)).

- The parser is described in [ARCHITECTURE §7](../ARCHITECTURE.md), "Job parsing (no AI)", and eligibility in [ARCHITECTURE §8](../ARCHITECTURE.md), "Eligibility (no GIS, no AI)".
- The F4 acceptance criterion is "zero AI calls; rules can be added without code changes; accuracy reported on a fixed test set" ([PRD F4](../PRD.md)).

## Consequences

- A value with conflicting evidence is `unknown`, never guessed. Each known value records its origin, `api` or `rule:<id>` ([ARCHITECTURE §7](../ARCHITECTURE.md)).
- The quality numbers are reproducible. They are measured from `/data-sample`, so anyone can rerun them ([PRD §12.2](../PRD.md), item 8).
- A boundary test enforces the rule. `TestBoundary_NoLanguageModelOrCloudSDKPath` in `internal/ingest/boundary_test.go` fails when the ingestion, source, normalize, parse or geo packages import a language-model or cloud SDK path, or the AI run's own packages, or read `AI_PROVIDER_API_KEY` directly.
- Rules are added as data, without code changes ([PRD F4](../PRD.md)). A field no rule can read stays `unknown`.

## Sources

- DECISIONS 2026-11-27 (both rows).
- [ARCHITECTURE §7, §8, §14](../ARCHITECTURE.md); [PRD §3, §4, F4, §12.2 item 8](../PRD.md).
- `internal/ingest/boundary_test.go`.
