# 0006. Public code with private data

Status: Accepted. Decided 2026-11-27 (DECISIONS row of that date; license 2026-11-28); recorded 2026-12-22 (written after the decision, see [README](README.md)). The public code is at https://github.com/JorgeBoscan/techlatam.

## Context

The engine is code. What makes it accurate is the curated data it reads: sources, companies, parsing rules, places, taxonomy and scoring weights ([ARCHITECTURE §19](../ARCHITECTURE.md)). The aim is to "showcase the engine without giving away the data" (DECISIONS 2026-11-27, "Public code, private curated data").

## Options

The record gives the reason, not a list of alternatives: show the engine in public, and do not give the data away.

The license is a related choice: FSL-1.1-ALv2 "blocks competing products while allowing any other use; each version opens up as Apache 2.0 after two years" (DECISIONS 2026-11-28).

## Decision

The code is public. The curated data is always private ([ARCHITECTURE §19](../ARCHITECTURE.md)).

- **Public:** all code, Terraform, tests, the MCP server, the website, and `/data-sample`, an invented sample of every data file so tests and local runs work ([README](../../README.md); [ARCHITECTURE §19](../ARCHITECTURE.md)).
- **Private:** the data files. They never hold user data, job postings, secrets or Terraform values; the one exception is the admin emails in the global settings ([ARCHITECTURE §19](../ARCHITECTURE.md)).
- **Same formats.** The private data uses the same formats as `/data-sample`, validated by the same JSON Schemas in [`/schemas`](../../schemas) ([README](../../README.md)).
- **How it gets in.** An admin runs `admin refresh-config` or `POST /v1/admin/settings/refresh`. The refresh reads the one configured data repository at one commit (DECISIONS 2026-12-04). It is one of the few fixed outbound calls ([AGENTS.md](../../AGENTS.md), "Never fetch user-provided URLs", exception 1). The data repository is never checked out into this one ([ARCHITECTURE §19](../ARCHITECTURE.md)).
- **Contributions.** New companies, sources or parsing rules are data, not code. The production data is private, so they are proposed in an issue ([CONTRIBUTING](../../CONTRIBUTING.md)).

## Consequences

- Tests and local runs use `/data-sample` only ([AGENTS.md](../../AGENTS.md)).
- The published quality numbers are measured from `/data-sample`, so anyone can reproduce them ([PRD §12.2](../PRD.md), item 8). The jobs are invented, so they show regressions between rule versions, not real-world accuracy ([README](../../README.md)).
- The step before the code repository goes public is to check the git history for secrets and private data with `gitleaks` and to confirm `LICENSE.md` is present ([ARCHITECTURE §19](../ARCHITECTURE.md)); the repository is public now. Contributions need a DCO sign-off (DECISIONS 2026-12-05).
- Deployments never run on pull requests from forks ([ARCHITECTURE §20.2](../ARCHITECTURE.md), "CI safety on a public repo").
- Files in a data repository that are not data (notes, tooling, dot-folders) are skipped, and never named or quoted in a validation error. `TestValidate_NeverEchoesAnIgnoredFile` in `internal/datafile/ignored_test.go` checks it.

## Sources

- DECISIONS 2026-11-27, 2026-11-28, 2026-12-04, 2026-12-05.
- [ARCHITECTURE §19, §20.2](../ARCHITECTURE.md); [PRD §12.2](../PRD.md); [README](../../README.md); [CONTRIBUTING](../../CONTRIBUTING.md); [AGENTS.md](../../AGENTS.md).
- `internal/datafile/ignored_test.go`.
