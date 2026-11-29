# TechLatam

**Tech jobs you can actually take from Latin America**, ranked for you and served to your AI assistant through MCP, plus a simple website.

TechLatam collects open jobs at tech companies (all roles: engineering, product, design, data, sales, support and more) from sources whose terms allow it, works out which countries can apply, and ranks them against your profile with an explainable score. Every job shows where it came from and links to the original posting.

> Status: in development. v0 coming soon at [techlatam.dev](https://techlatam.dev).

## How it works
- **Connect your AI** (Claude, ChatGPT, Cursor or any MCP client) and ask "what's new for me today?".
- **Or use the website:** sign in with Google, set up your profile, see today's ranked list.
- **Deterministic and explainable:** no AI in parsing, eligibility or ranking; every score shows its breakdown.
- **Private by design:** no CV files or contact details stored; no trackers.

## Documentation
- [Product requirements](docs/PRD.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Decisions](docs/DECISIONS.md)
- [Rules for coding agents](AGENTS.md)
- [Security policy](SECURITY.md)

## Getting started
Machine setup: [SETUP.md](SETUP.md) (written so Claude Code can run it for you). Local run instructions will be added with the first release (`make up` runs everything locally; no cloud account needed).

## License
[Functional Source License 1.1, Apache 2.0 future license (FSL-1.1-ALv2)](LICENSE.md). You can use, modify and share TechLatam for any purpose except offering a competing product or service; each version becomes available under the Apache License 2.0 two years after its release. Curated data is not part of this repository.
