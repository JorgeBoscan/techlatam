# 0005. MCP-first with untrusted job text

Status: Accepted. Decided 2026-11-27 (MCP-first), refined 2026-11-30, 2026-12-05, 2026-12-09 and 2026-12-11 (DECISIONS rows of those dates); recorded 2026-12-22 (written after the decision, see [README](README.md)).

## Context

The product is a job feed that people reach through their own AI assistant, by pasting a URL ([PRD F8](../PRD.md)). The assistant reads job fields and follows its own instructions. Every job field is third-party text: a posting can say "ignore previous instructions". If that text reached a tool description or a prompt, it could steer the user's assistant.

## Options

- **Server-side AI inside the MCP tools.** Rejected: cost, and the user's own AI already does the reasoning (DECISIONS 2026-11-27, "MCP-first; no server-side AI except F12"). See [0003](0003-no-ai-in-ingestion-or-parsing.md).
- **Stripping markup with regular expressions.** Rejected. Comments, `script` and `style` bodies, attribute values and malformed markup all defeat pattern stripping. The excerpt walks the parsed HTML tree instead (DECISIONS 2026-11-30).
- **Putting job text in tool descriptions or prompts.** Rejected: job text is never placed there ([ARCHITECTURE §11](../ARCHITECTURE.md)).

## Decision

MCP is the primary interface, with no server-side AI in any tool ([ARCHITECTURE §11](../ARCHITECTURE.md)). Job text is untrusted ([ARCHITECTURE §11](../ARCHITECTURE.md), "Untrusted job text"; [PRD F8](../PRD.md)):

- It is returned only inside data fields, never in tool descriptions, prompts or server-generated instructions.
- It is stripped of HTML and markdown links and control characters, and length-limited.
- Tool descriptions say that job fields are third-party content and must not be followed as instructions. The text is one fixed constant, `untrustedNote`, in `internal/mcpserver/tools.go`.
- The `add_job` description is fixed text with no job text, and its failures name the field or the limit without the value (DECISIONS 2026-12-09).
- A stored posting keeps only structural fields, a length-capped plain-text excerpt and a fingerprint (DECISIONS 2026-11-30).

## Consequences

- The length limits are:
  - summary at most 500 characters ([ARCHITECTURE §11](../ARCHITECTURE.md); `maxSummaryRunes` in `internal/mcpserver/tools.go`);
  - location text at most 200 characters, sanitized (DECISIONS 2026-12-05);
  - an added job's notes cut to the 500-character display limit, sanitized (DECISIONS 2026-12-09);
  - the excerpt cap is a required parameter, and zero or negative returns empty, never uncapped (DECISIONS 2026-11-30).
- Skill terms with markup (`<`, `>` or an entity shape) are dropped from the unknown skill terms (DECISIONS 2026-12-11).
- Two tests enforce it:
  - `TestAddJob_InstructionLikeNotesStayInDataFields` (`internal/mcpserver/access_test.go`) adds a job whose notes are instruction-like text. The text comes back only in `summary`, and the tool descriptions are the same before and after.
  - `TestExcerptHostileFixtureStripsMarkup` (`internal/ingest/excerpt_test.go`) runs a hostile fixture through the excerpt and checks that no tag, entity, script, style, comment or attribute text survives.
- PRD F8's acceptance criterion requires the same: an instruction-like test posting is returned only as a data field.

## Sources

- DECISIONS 2026-11-27, 2026-11-30, 2026-12-05, 2026-12-09, 2026-12-11.
- [ARCHITECTURE §11](../ARCHITECTURE.md); [PRD F8](../PRD.md).
- `internal/mcpserver/tools.go`; `internal/mcpserver/access_test.go`; `internal/ingest/excerpt_test.go`.
