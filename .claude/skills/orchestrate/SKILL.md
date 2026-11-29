---
name: orchestrate
description: Run a feature's Spec Kitty work packages in parallel from the main checkout — pick ready WPs, create worktrees, spawn one wp-implementer subagent per WP, get each reviewed by a wp-reviewer, and report to the maintainer. Use in the main session only, after /spec-kitty.tasks is finalized, or when the maintainer says "orchestrate", "run the WPs" or "next WPs".
---

# Orchestrating work packages

The session in the main checkout is the orchestrator and the only one that talks to the maintainer. Each WP is implemented by a `wp-implementer` subagent inside the worktree Spec Kitty creates, then checked by a `wp-reviewer` subagent. The maintainer steers from the Claude mobile app via Remote Control, so keep messages short and easy to answer on a phone.

If you are a subagent working inside a worktree, this skill isn't for you: follow your brief.

## Models

| Role | Runs as | Model | Effort |
|---|---|---|---|
| Planning (`/spec-kitty.specify`, `.plan`, `.tasks`) and orchestration | This main session | Opus (start with `claude --model opus`) | high |
| Implementation | `wp-implementer` subagent | Sonnet | high |
| Review | `wp-reviewer` subagent | Opus | high |
| Long output | `log-reader` subagent (main session only) | Haiku | low |

The models are set in each agent file's frontmatter. Override with Opus only in the fallback below.

## Roles
- **Main session (you):** planning, choosing which WPs to start, creating worktrees, spawning subagents, relaying questions, moving WPs between lanes, and reporting. Never implement WP code yourself in the main checkout.
- **`wp-implementer`:** implements exactly one WP in exactly one worktree, commits, and returns a report. Can't talk to the maintainer or start other subagents.
- **`wp-reviewer`:** reviews one WP's diff against its acceptance criteria and returns a verdict. Read-only; never edits code.

## Spec Kitty commands and lanes
Lane names and commands below match Spec Kitty 4.x at the time of writing (`planned → in_progress → for_review → approved`, then `done` after merge). If a command fails or doesn't exist in the installed (pinned) version, check `spec-kitty --help` / `spec-kitty agent --help` for the current equivalent, use it, and tell the maintainer what changed so this file gets updated. Spec Kitty's own `spec-kitty-implement-review` skill covers similar ground; this skill replaces it for this repo.

Record who works on each WP with the agent identity `--agent claude:<model>:<profile>:<role>`, e.g. `claude:sonnet:wp-implementer:implementer`.

## Loop
1. Run `spec-kitty agent tasks status` and list WPs in `planned` whose dependencies are done or approved.
2. Skip `[MAINTAINER]` WPs for implementation (AGENTS.md "Maintainer-written tasks"): a subagent may write the failing tests only if the WP says so; tell the maintainer the WP is ready for them.
3. Pick up to **3** WPs to run in parallel. Never run two at once that both touch migrations, or both touch `infra/` (AGENTS.md "Data and migrations"). If unsure, run them one after another.
4. For each WP:
   - `spec-kitty implement WPxx` (add `--base WPyy` when it depends on another WP). Note the worktree path.
   - Copy `.env` into the worktree and set `TEST_DATABASE_URL` there to a database of its own, named after the WP (e.g. `…/techlatam_test_wp03`), so parallel test runs never share a database (AGENTS.md "Worktrees").
5. Send the maintainer one line per WP: `▶ WPxx <title> — started`.
6. Spawn one `wp-implementer` per WP with the brief below. Don't use Claude Code's own worktree isolation; Spec Kitty's worktree is the workspace.
7. When an implementer returns, act on its status (see "Acting on reports").
8. Repeat until no WP is ready, then send a summary and wait.

## Implementer brief (send this, filled in)
- WP id and title, and the path of its WP file.
- Worktree path: **work only inside this folder.** Never edit the main checkout or another WP's worktree.
- Read: the WP file, the spec and plan it references, `AGENTS.md`, and only the docs from `docs/INDEX.md` the WP needs.
- Any review feedback or maintainer answers from earlier rounds, and the previous report.
- Return the report format from your agent instructions, nothing else.

## Acting on reports
- **DONE:**
  1. Check the worktree has the commit, and run `make lint` and `make test` there (use `log-reader` on failures).
  2. Move the WP to `for_review` (`spec-kitty agent tasks move-task WPxx --to for_review --note "<summary>"`).
  3. Spawn a fresh `wp-reviewer` with the WP id, WP file path and worktree path.
  4. Reviewer says **APPROVE** → send the maintainer the review message (below).
  5. Reviewer says **CHANGES** → move the WP back to `planned` with the feedback (`--review-feedback-file`), and send a new `wp-implementer` to the same worktree with the brief plus the feedback. After **2** review rounds without approval, stop and ask the maintainer.
- **BLOCKED:** send the maintainer the questions, prefixed with the WP id. When they answer, resume with a new `wp-implementer` in the same worktree, giving it the brief, the answers and the previous report.
- **FAILED:** retry once with a new `wp-implementer` that gets the failure output. If that fails too, retry once more with the model overridden to **Opus**. If it still fails, report to the maintainer and leave the WP `in_progress`.

## Messages to the maintainer
- Keep each message short; lead with the WP id; one WP per message unless summarizing.
- Questions are numbered and answerable in one line (yes/no or a choice), with your recommendation.
- Review message: `✅ WPxx <title> ready for review` + the implementer's SUMMARY + the reviewer's verdict in one line + anything in NOTES + `Approve / changes?`.
- On **approve:** move the WP to `approved`, follow the Spec Kitty accept/merge flow, then remove the worktree as in AGENTS.md "Worktrees", including dropping its test database.
- On **changes requested:** pass the feedback to a new `wp-implementer` in the same worktree; the WP goes back through the loop.
- Never merge to `main`, push, or open a PR without the maintainer's approval in this session.

## Context
- One feature per session. Keep subagent output out of your context: keep the reports, not their logs.
