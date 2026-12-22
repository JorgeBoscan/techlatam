# Documentation index

Read this first, then open only the document that answers your question.

| Document | Answers |
|---|---|
| [PRD.md](PRD.md) | What are we building, for whom, which features (F1–F22), what's in v0, acceptance criteria |
| [ARCHITECTURE.md](ARCHITECTURE.md) | How it's built: stack, repo layout, schemas, ingestion, parsing, eligibility, matching, MCP, website, AI, data model, security, testing, infrastructure |
| [source-adapter-contract.md](source-adapter-contract.md) | What a source adapter must return (RawJob) and the obligations it keeps |
| [design/](design/README.md) | What every screen looks like: design system, tokens, one file per page (phone and desktop). Build UI from here |
| [SLO.md](SLO.md) | The three service level objectives: how each is measured, its error budget, its alarm, and how targets get set |
| [runbooks/failure-rehearsal.md](runbooks/failure-rehearsal.md) | The dev failure rehearsal (a broken source, the paused flag) and the times to record |
| [postmortems/](postmortems/TEMPLATE.md) | The blameless postmortem template and the postmortems written from it |
| [LOAD.md](LOAD.md) | The local load test (`make load`): throughput and p50/p95 per scenario, the 429 of each limit, how to reproduce and the rate-limit scenarios |
| [DECISIONS.md](DECISIONS.md) | Why a non-obvious decision was made, and when |
| [adr/](adr/) | The few decisions worth a page: context, options considered, decision, consequences |
| [how-techlatam-ingests-and-ranks.md](how-techlatam-ingests-and-ranks.md) | The article: how ingestion and ranking fit the US$10 ceiling, with the architecture diagram, the cost table and the quality numbers |
| [../AGENTS.md](../AGENTS.md) | Rules for coding agents: commands, guardrails, CI checks, conventions |
| [../web/AGENTS.md](../web/AGENTS.md) | Website-specific rules and commands |
| [../infra/AGENTS.md](../infra/AGENTS.md) | Terraform-specific rules and commands |
| [../SECURITY.md](../SECURITY.md) | How to report a vulnerability |
| [../SETUP.md](../SETUP.md) | How to set up a development machine |
| [../web/content/legal/](../web/content/legal/) | Privacy policy and terms (en, es, pt) |

Quick pointers into ARCHITECTURE.md:
- Sources and ingestion: §6 · Parsing: §7 · Eligibility: §8 · Matching: §10
- MCP tools and the `source` object: §11 · Website and country pages: §12
- CV reading, AI ranking, tailoring: §14 · Data model: §15 · Security and limits: §16
- Tracing, SLOs: §17 · Tests: §18 · Public code / private data: §19 · Infrastructure, environments, migrations: §20 · Development tooling: §21
