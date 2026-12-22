# Design records

One page per decision that had real alternatives and lasting consequences. Everything else goes in [../DECISIONS.md](../DECISIONS.md) as a single line.

- Numbered in the order they are written (`0001-…`), never renumbered.
- One page: context, the options considered, the decision, its consequences.
- Written in the pull request that makes the decision (AGENTS.md).
- Superseded records are marked superseded and kept. Never edit one to agree with what replaced it.

## Records

- [0001. Serverless over containers](0001-serverless-over-containers.md)
- [0002. Neon over RDS](0002-neon-over-rds.md)
- [0003. No AI in ingestion or parsing](0003-no-ai-in-ingestion-or-parsing.md)
- [0004. Cost kill switch and the data rights that survive it](0004-cost-kill-switch-and-data-rights.md)
- [0005. MCP-first with untrusted job text](0005-mcp-first-untrusted-job-text.md)
- [0006. Public code with private data](0006-public-code-private-data.md)
- [0007. When not to add queue fan-out](0007-when-not-to-add-queue-fan-out.md)

These seven were written on 2026-12-22, after their decisions, to meet PRD §12.2 item 12, so they do not follow the "written in the pull request that makes the decision" rule. Each one's Status line gives the decision's own date.
