# Contributing

Thanks for helping. TechLatam is a one-person project, so a short issue before a large change saves us both time.

## Before you start
- **Bugs and ideas:** open an issue. Say what you expected, what happened, and how to reproduce it.
- **Security problems:** never in a public issue; see [SECURITY.md](SECURITY.md).
- **Product guardrails** in [AGENTS.md](AGENTS.md) are not up for negotiation in a PR: no LLM calls outside the two website AI features, no payments, no new sources outside PRD §8 or fetching that a source's terms or robots.txt forbid, no auto-apply, no stored CV files or contact details, no third-party scripts. A PR that needs one of these changed starts as an issue.
- New companies, sources or parsing rules are data, not code. The production data is private; propose them in an issue.

## Set up
Follow "Run it locally" in the [README](README.md) first. To run the checks as well you need the linters and scanners: [SETUP.md](SETUP.md) lists every tool and version (it is written so a coding agent can run it for you). Install the website's dependencies with `npm ci --ignore-scripts` in `web/`, or `make lint` fails with `eslint: command not found`.

## Make a change
- Work on a branch, test first: write or update the test that fails, then the code.
- Contracts first: change `api/openapi.yaml` or `/schemas`, then run `make generate` and commit the result. Never edit generated code.
- One concern per PR. Don't change unrelated code; open an issue for it instead.
- Record a non-obvious decision in [docs/DECISIONS.md](docs/DECISIONS.md). Screens follow the design in [docs/design/](docs/design/README.md) at 390 px and 1440 px.

## Checks
Run these before you open the PR, and paste their result in the description:

```bash
make fmt     # formatters
make lint    # every linter, zero warnings
make test    # Go (-race), integration on a fresh Postgres, website tests
make e2e     # Playwright at 390x844 and 1440x900
```

Disabling a lint rule needs a reason on the same line (`//nolint:<linter> // reason`, `// eslint-disable-next-line <rule> -- reason`).

## Notes for local runs
- `make test` creates the database in `TEST_DATABASE_URL` if it is missing and **resets it at the start of every run**. If you work in several git worktrees, give each its own `TEST_DATABASE_URL` and its own `API_PORT`/`MCP_PORT` pair in its `.env` (see `.env.example`). Run `make up` from one checkout only and share the containers.
- If your local Postgres volume was created by Postgres 17, the 18.7 image refuses to start (`Error: in 18+, these Docker images are configured to store database data in a format…`). Run `docker compose down -v` once: every local table is rebuilt by `make up` and `/data-sample`.

## Sign off your commits (DCO)
Every commit needs a `Signed-off-by` line, which certifies the [Developer Certificate of Origin](https://developercertificate.org/): you wrote the change, or have the right to submit it, under the project's [license](LICENSE.md) (FSL-1.1-ALv2). `git commit -s` adds it from your `user.name` and `user.email`:

```
Signed-off-by: Your Name <you@example.com>
```

Forgot it? `git commit --amend -s` for the last commit, or `git rebase --signoff main` for the whole branch, then force-push your branch. A PR without a sign-off on every commit is not merged.
