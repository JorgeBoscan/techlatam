# SETUP.md — development machine for `techlatam`

Instructions for a coding agent (Claude Code) to prepare this machine for working on techlatam. A human can follow them too.

## How to run this

> Read this file and set up my machine for developing this repository. Follow every section in order, skip anything already installed at a suitable version, and finish with the verification checklist.

## Rules for the agent

- **Detect the OS first** (macOS, Linux, or Windows). On Windows, work inside **WSL 2 (Ubuntu)**; if WSL isn't installed, stop and tell the maintainer how to install it (`wsl --install` in an administrator PowerShell, then reboot).
- **Use the OS's normal package manager:** Homebrew on macOS (install it if missing, after asking); `apt` on Ubuntu/WSL.
- **Ask before** any `sudo` command, before changing shell startup files (`~/.zshrc`, `~/.bashrc`), and before installing anything not listed here.
- **Never** create cloud accounts, enter credentials, accept paid plans, or write secrets to files. AWS, Neon and Google credentials are set up later by the maintainer.
- **Pin versions** where this file says so. When it says "latest", record the version you installed in the final report.
- **Don't modify the repository** except to create `.env` from `.env.example` when that file exists.
- End with a short report: what you installed, the versions, anything skipped and why, and anything that needs the maintainer.

## 1. Base tools

| Tool | Version | Check |
|---|---|---|
| Git | latest | `git --version` |
| GitHub CLI (`gh`) | latest | `gh --version` (then ask the maintainer to run `gh auth login`) |
| make | any | `make --version` |
| jq | latest | `jq --version` |
| curl, unzip | any | — |

Configure Git only if not already set: ask the maintainer for `user.name` and `user.email`; set `pull.rebase=true` and `init.defaultBranch=main`.

## 2. Languages

| Tool | Version | How |
|---|---|---|
| Go | `1.27.4` (`go.mod` `toolchain` line) | Official tarball or Homebrew; make sure `$(go env GOPATH)/bin` is on `PATH` |
| Node.js | `26.13.1` (`.nvmrc`) | Through `fnm` or `nvm` so the version can follow `.nvmrc` |
| Python + `uv` | Python 3.12+; `uv` latest | `uv` from its official installer or Homebrew (needed for Spec Kitty and checkov) |

## 3. Containers (local database and mail)

- **Docker** with Compose v2: Docker Desktop on macOS and Windows (with WSL integration enabled for the Ubuntu distro); Docker Engine on Linux (add the user to the `docker` group after asking).
- Check: `docker run --rm hello-world` and `docker compose version`.

## 4. Go tools

Pinned Go tools (`gotestsum`, `sqlc`, `goose`, `oapi-codegen`) are declared in `go.mod` with `tool` directives and run with `go tool <name>`; nothing to install globally for them.

Install globally:

| Tool | How | Check |
|---|---|---|
| golangci-lint **2.15.0** | Official install script or Homebrew | `golangci-lint --version` shows 2.15.0 |
| gopls | `go install golang.org/x/tools/gopls@latest` | `gopls version` |
| govulncheck | `go install golang.org/x/vuln/cmd/govulncheck@latest` | `govulncheck -version` |

## 5. Security and quality scanners

| Tool | How | Check |
|---|---|---|
| gitleaks | Homebrew or the GitHub release binary | `gitleaks version` |
| OSV-Scanner | Homebrew or `go install github.com/google/osv-scanner/v2/cmd/osv-scanner@latest` | `osv-scanner --version` |
| checkov | `uv tool install checkov` | `checkov --version` |

## 6. Infrastructure tools

| Tool | Version | How | Check |
|---|---|---|---|
| Terraform | `1.17.2` (pinned in `infra/`, `required_version`) | `tfenv` or HashiCorp's apt/Homebrew repository | `terraform version` |
| tflint | latest | Homebrew or the official install script; then `tflint --init` inside `infra/` once it has `.tflint.hcl` | `tflint --version` |
| AWS CLI v2 | latest | Official installer. **Don't configure credentials**; the maintainer sets up IAM Identity Center login later | `aws --version` |

## 7. Website tools

- TypeScript language server for agents: `npm install -g typescript typescript-language-server`.
- Project dependencies: `web/package-lock.json` exists now, so run `npm ci --ignore-scripts` in `web/` (supply-chain posture: install scripts stay off). **Required**: without this, `make lint` fails (`eslint: command not found`) and `make test`'s web tests cannot run.
- Playwright browsers: a separate explicit step, never an install hook — once the e2e setup exists, `npx playwright install --with-deps chromium` in `web/`.

## 8. Spec-driven workflow: Spec Kitty

- Install the **latest 4.x release candidate, pinned to an exact version**. Check Spec Kitty's releases for the newest RC, then for example: `uv tool install 'spec-kitty-cli==4.0.0rc8'`. A plain install picks the stable 3.x line, which is not what this project uses.
- Check: `spec-kitty --version`.
- **Apply our fixes:** `make spec-kitty-patch`, now and after every install or upgrade of Spec Kitty. It patches known bugs in the installed copy until upstream fixes them (`scripts/dev/spec-kitty-patches/`), skips what's already applied, and refuses another version.
- **Don't run `spec-kitty init`**; the maintainer runs it once for the repository.

## 9. Claude Code tooling

1. **Claude Code** itself: check `claude --version`; install or update with the official method if missing.
2. **Code intelligence:** inside Claude Code, open `/plugin` and install the official code-intelligence (language server) plugins for **Go** and **TypeScript**, if available in the current version. They use the `gopls` and `typescript-language-server` installed above.
3. **RTK** (shortens command output): install it following the instructions in its README (github.com/rtk-ai/rtk), then check `rtk --version`. This repo's hook (`.claude/hooks/rtk-rewrite.sh`) already decides which commands use it, so **don't run RTK's own global hook installer**, or commands would be rewritten twice.
4. Make the repo's hook scripts executable: `chmod +x .claude/hooks/*.sh`.
5. **Models:** start the main (planning and orchestrating) session on Opus: `claude --model opus`. The subagents choose their own models in `.claude/agents/` (`wp-implementer` Sonnet at high effort, `wp-reviewer` Opus, `log-reader` Haiku); don't change them per machine.
6. **CodeGraph is not installed now.** It's enabled after the v0 release (see `docs/ARCHITECTURE.md` §21).

## 10. Local environment

- If `.env.example` exists and `.env` doesn't: `cp .env.example .env`. Never put real secrets in it.
- If `docker-compose.yml` exists: `docker compose up -d`, then check Postgres and Mailpit are healthy.
- If the `Makefile` exists: run `make lint` and `make test` and report the results.

## 11. Verification checklist

Report each line as ✅ (with version) or ❌ (with reason):

- [ ] OS detected; WSL 2 if on Windows
- [ ] git, gh, make, jq
- [ ] Go (matches `go.mod` if present), Node (matches `.nvmrc` if present), uv
- [ ] Docker and Compose running
- [ ] golangci-lint 2.x, gopls, govulncheck
- [ ] gitleaks, osv-scanner, checkov
- [ ] Terraform, tflint, AWS CLI (no credentials configured)
- [ ] typescript-language-server
- [ ] Spec Kitty 4.x RC (exact version recorded)
- [ ] Claude Code, code-intelligence plugins, RTK
- [ ] `.claude/hooks/*.sh` executable
- [ ] `make lint` and `make test` (only once the Makefile exists)

**Needs the maintainer:** `gh auth login`, Git name and email, anything that needed `sudo`, and any ❌ above.
