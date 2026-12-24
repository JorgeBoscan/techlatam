---
name: orchestrate
description: Run a feature's Spec Kitty work packages in parallel from the main checkout — pick ready WPs, create worktrees, spawn one wp-implementer subagent per WP, get each reviewed by a wp-reviewer, and report to the maintainer. Use in the main session only, after /spec-kitty.tasks is finalized, or when the maintainer says "orchestrate", "run the WPs" or "next WPs".
---

# Orchestrating work packages

The session in the main checkout is the orchestrator and the only one that talks to the maintainer. Each WP is implemented by a `wp-implementer` subagent inside the worktree Spec Kitty creates, then checked by a `wp-reviewer` subagent. The maintainer steers from the Claude mobile app via Remote Control, so keep messages short and easy to answer on a phone.

If you are a subagent working inside a worktree, this skill isn't for you: follow your brief.

## Models

**Two different identities, both required — do not confuse them.**

| | What it is | Where it goes |
|---|---|---|
| `subagent_type` + `model` | Which agent definition runs, and on which model | The **Agent tool** spawn |
| `--agent` / `--profile` | What Spec Kitty **records** as the actor | Every `spec-kitty` command that moves a work package |

Getting the first right does nothing for the second. An implement transition recorded as `claude::` — tool but no profile — makes Spec Kitty's independence gate refuse the later approval outright (`REVIEW_NOT_INDEPENDENT`), because it needs a profile on **both** sides to prove the approver differs from the implementer. A genuine, independent review in hand does not help: the transition is refused, and the only ways out are re-emitting the claim with a real identity or having the maintainer record the approval. `--self-review-fallback --force` would write a false history; never use it.

So: `--agent claude::implementer-ivan` (or `--agent claude --profile implementer-ivan`) on implement-side transitions, and the reviewer profile on approvals. `spec-kitty agent action implement` in particular must get `--agent claude::<profile>`: a plain `--profile` is dropped at the claim, and the review-independence check then fails.

**Set `subagent_type` and `model` on every spawn.** The table below is what the agent files declare, but frontmatter does not bind a spawn that omits the fields — an unset model inherits the orchestrator's. Measured across the v0 missions, one session spawned 63 subagents with no agent type at all and 37 of them silently ran on Opus.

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
- **`log-reader`:** reads long output — failing suites, CI logs, build output, lint output — and returns the failures, their likely causes and `file:line` pointers. Read-only, Haiku, low effort.

**Never read a failing suite's output yourself, and never spawn `general-purpose` for work a read-only reader can do.** Both are the same mistake: output that costs almost nothing to read on Haiku gets read at orchestrator rates instead, and a failing suite is the longest output in the run. Measured across v0-01, v0-02, v0-06 and v0-07: `log-reader` was dispatched **4 times**, `general-purpose` **49 times** — and `general-purpose` inherits the session model, so most of that was Opus doing Haiku's job.

Reach for `log-reader` when: a suite or gate fails and you need to know why; a CI run is red; a build or lint produces more than a screen; you want the one failing line out of a long file. Reach for `general-purpose` only when the task genuinely needs to write something or make a judgement a reader cannot.

The `orchestrator-output-guard.sh` hook already denies the orchestrator running suites and reading whole files or diffs. The hook blocks the behaviour; this rule says where the work goes instead.

## Spec Kitty commands and lanes
Lane names and commands below match Spec Kitty 4.x at the time of writing (`planned → in_progress → for_review → approved`, then `done` after merge). If a command fails or doesn't exist in the installed (pinned) version, check `spec-kitty --help` / `spec-kitty agent --help` for the current equivalent, use it, and tell the maintainer what changed so this file gets updated. Spec Kitty's own `spec-kitty-implement-review` skill covers similar ground; this skill replaces it for this repo.

Record who works on each WP with the agent identity `--agent claude:<model>:<profile>:<role>`, e.g. `claude:sonnet:wp-implementer:implementer`.

## Before the loop: cap the work packages

**Never run `/spec-kitty.tasks` as one shot.** It materialises whatever it generates, and what it generates is too fine: v0-01 produced 11 packages for a Makefile, a Compose file, a contract and some migrations; v0-06 produced 22 for a website. Each package costs a lane, a worktree, an `.env`, a port pair, a dispatch, a review and often two or three rework cycles — overhead that does not shrink with the size of the package.

Use the three-command split and prune in the middle:

```
/spec-kitty.tasks-outline     # manifest only — nothing materialised yet
    ↓  prune to 6–8 packages here
/spec-kitty.tasks-packages
/spec-kitty.tasks-finalize
```

Pruning rules: **merge anything under half a day's work**, and draw the boundary at **one package per owned file-set, not per subtask**. Two packages touching the same files should be one.

**Then, at `tasks-finalize`: every acceptance criterion names its falsifier.** Not "assert X holds" but "a change that does Y must fail this test." This is the single highest-leverage line in the file, because the dominant rejection class across v0-01, v0-02 and v0-06 was not an implementation that missed the spec — it was a test that passed without proving the property, written against a criterion that did not say enough.

Worked example. v0-02's T074 said "no full description is stored". A test asserting it is absent from `jobs.summary` and `jobs.title` satisfies that, and a change routing the description into `jobs.external_id` passed the whole suite. The criterion that would have produced the right test first time: *"a change writing the description into **any** text, varchar or jsonb column in the schema must fail this test."* That is what it became — a runtime `information_schema` scan over 96 columns — two review cycles later.

The cost of writing the falsifier is one sentence. The cost of omitting it was, repeatedly, two or three implement-review rounds: WP10 took three cycles with `close.go` **byte-identical throughout** — the code was right from cycle 1 and only the tests were wrong.

## Before the loop: `/spec-kitty.analyze` is required

**Never propose, start or spawn an implementer until `/spec-kitty.analyze` has run on this mission and its findings are resolved or explicitly accepted.** It is the cross-artifact consistency check between spec, plan and tasks, and it is cheap compared with discovering the same contradiction inside eleven work packages.

- Run it after `/spec-kitty.tasks` is finalized and before anything in the Loop below.
- Re-run it after any change to the spec, the plan or the work packages — including after a rejection that rewrites a WP.
- Report its findings to the maintainer first. If one is being accepted rather than fixed, say so in one line and say why; do not let it pass silently.
- If the maintainer asks to skip it, say what the skip risks and ask them to confirm. Their confirmation is the decision; record it in the mission.

## Loop
1. Run `spec-kitty agent tasks status` and list WPs in `planned` whose dependencies are done or approved.
2. Skip `[MAINTAINER]` WPs for implementation (AGENTS.md "Maintainer-written tasks"): a subagent may write the failing tests only if the WP says so; tell the maintainer the WP is ready for them.
3. Pick up to **3** WPs to run in parallel. Never run two at once that both touch migrations, or both touch `infra/` (AGENTS.md "Data and migrations"). If unsure, run them one after another.
4. For each WP:
   - `spec-kitty implement WPxx` (add `--base WPyy` when it depends on another WP). Note the worktree path.
   - Copy `.env` into the worktree and set `TEST_DATABASE_URL` there to a database of its own, named after the WP (e.g. `…/techlatam_test_wp03`), so parallel test runs never share a database (AGENTS.md "Worktrees").
5. Send the maintainer one line per WP: `▶ WPxx <title> — started`.
6. Spawn one `wp-implementer` per WP with the brief below, setting **both** `subagent_type` and `model` explicitly — `subagent_type: wp-implementer`, `model: sonnet`. Reviews are `subagent_type: wp-reviewer`, `model: opus`. Never rely on inheritance (an unset model inherits the orchestrator's, which is Opus) and never use `general-purpose` for work a defined agent covers: you lose the agent's brief, its effort setting, its output contract, and its restricted tool set — and a general-purpose agent explores more and burns more context for the same result. Don't use Claude Code's own worktree isolation; Spec Kitty's worktree is the workspace.
7. When an implementer returns, act on its status (see "Acting on reports").
8. Repeat until no WP is ready, then send a summary and wait.
9. **Every 3–4 work packages, tell the maintainer you are at a safe point to restart or `/clear` this session.** Context re-read is this project's dominant cost — measured at 97.6% of all tokens — and an orchestrator at a full window pays roughly 500k per turn against ~20k for a fresh one, on every call including trivial ones. Mission state is on disk, so a restart loses nothing provided `spec-kitty status`, the work package files, the event log and a committed handover file carry what a cold session needs. A safe point means: no subagent running, every lane committed.

## Implementer brief (send this, filled in)
- WP id and title, and the path of its WP file.
- Worktree path: **work only inside this folder.** Never edit the main checkout or another WP's worktree.
- Read: the WP file, the spec and plan it references, `AGENTS.md`, and only the docs from `docs/INDEX.md` the WP needs.
- Any review feedback or maintainer answers from earlier rounds, and the previous report.
- **The falsifier for each acceptance criterion**, from the WP file. The implementer must watch each new test fail against the change the criterion names, then pass once it is restored, and report both. A test written against a bug nobody reproduced is how a vacuous assertion gets in: `alternates.test.ts` asserted output was "identical regardless of which locale asked" while the function never read its locale argument, so it could not fail by construction.
- **Which rigour tier this WP is in** (below). Full-rigour properties are mutation-proven without exception; elsewhere, mutation-prove the assertions that carry the WP's own acceptance criteria and say plainly which you did not.
- Return the report format from your agent instructions, nothing else.

## Rigour tiers

Blanket mutation-proof-everything is too expensive and blanket read-it-and-judge is how seven hollow greens reached review. Split it:

**Full rigour — mutation-proven, no exceptions, and a timebox never reaches these:** privacy, admin access, source disclosure, ingestion isolation, and accessibility. **Design fidelity is full rigour too, proven by screenshots, not mutation:** every WP that changes a screen hands the reviewer screenshots of its built pages at 390 px and 1440 px, next to their references in `docs/design/screenshots/`, plus a must-match list read from each `docs/design/pages/*.dc.html` source, and the reviewer checks one against the other by eye (web/AGENTS.md). The whole v0-06 website reached `main` with every test green and not one page matching its design. Each of those has produced a real defect in this project, accessibility twice (`text-white` compiling to zero rules at 3.3:1 on the primary CTA, and 48 touch-target failures across four routes).

**Normal rigour — mutation-prove the assertions carrying the WP's acceptance criteria**, read the rest. Say which is which in the report; "I read it and it looks right" and "I broke it and watched it fail" must not arrive in the same words.

A reviewer re-establishes full-rigour items **by execution, independently** — not by reading the implementer's report. If a reviewer cannot establish one by execution, it is reported unverified rather than passed.

## Spec Kitty approvals: four rules
Each of these broke a mission's consolidate on 2026-12-04.
1. **Approved is final.** An approval is bound to the reviewed commit; any later commit on that lane, or a WP editing an approved WP's owned files, is refused at consolidate (`LANE_MOVED_AFTER_APPROVAL`, or in `single_branch` missions `SINGLE_BRANCH_IMPLEMENTATION_MISSING`). New work goes into a WP not yet approved. If it belongs to the approved WP, reopen it the normal way: an unforced move back with `--review-feedback-file`, a new implementation commit, and a fresh independent approval.
2. **A lane takes changes only from its own mission branch,** through Spec Kitty's sync. Never merge `main` or another mission's branch into a lane: other missions' `kitty-specs/` arrive with it, and the planning-artifact guard refuses every normal move after that. `main` enters the mission branch at the start, before the WPs that need it are claimed, and the feature branch once after consolidate.
3. **No `--force` on a lane move.** A forced approval is not a review approval and fails at consolidate. When a guard refuses, report the exact text and stop on that WP.
4. **Nothing but `kitty-specs/` on a lane or on the mission branch before the WP is claimed (v1-47).** Any other commit there before the claim breaks the lane's sync with its mission branch. Two ways out: put the work in a WP, or land it on `main` first.
Before consolidating, run `spec-kitty consolidate --dry-run --target <feature branch>` and `git merge-tree` on each pair of lanes, and fix what they find in WPs not yet approved.

## Acting on reports
- **DONE:**
  1. Check the worktree has the commit, and run `make lint` and `make test` there (use `log-reader` on failures).
  2. Move the WP to `for_review` (`spec-kitty agent tasks move-task WPxx --to for_review --note "<summary>"`). First run `spec-kitty agent tasks mark-status <Txxx> --status done` for each of the WP's subtasks (`--wp WPxx --mission <slug>`), or the move is refused.
  3. Spawn a fresh `wp-reviewer` with the WP id, WP file path and worktree path.
  4. Reviewer says **APPROVE** → check the verdict actually establishes what it claims before relaying it: a full-rigour item must be re-established by execution, and a new test must have been watched failing. An approval whose evidence is "reviewed and looks correct" on a full-rigour property is not an approval; send it back. Then send the maintainer the review message (below).
  5. Reviewer says **CHANGES** → move the WP back to `planned` with the feedback (`--review-feedback-file`), and send a new `wp-implementer` to the same worktree with the brief plus the feedback. After **2** review rounds without approval, stop and ask the maintainer.
- **BLOCKED:** send the maintainer the questions, prefixed with the WP id. When they answer, resume with a new `wp-implementer` in the same worktree, giving it the brief, the answers and the previous report.
- **FAILED:** first decide whether the work failed or the **account** did. A rate-limit death ("You've hit your session limit", "resets <time>") is **not** a task failure: a retry fails identically, and the ladder's last rung would spend Opus on an error that has nothing to do with the work. On a rate limit — stop dispatching entirely, sweep for salvage (below), record the stop state on disk, and wait for the reset. Otherwise: retry once with a new `wp-implementer` that gets the failure output; if that fails too, retry once more with the model overridden to **Opus**; if it still fails, report to the maintainer and leave the WP `in_progress`.
- **After any abrupt stop, sweep every worktree** — not only the ones whose agents died, because reviewers run mutations too. Check three things in each: a dirty tree, `git stash list`, and `*.orig` / `*.rej` / `*.bak` / `*~`. A half-finished perturbation left in a working tree is the real hazard: the next implementer's `git checkout --` bakes it in. The exposure window is narrow — most agents die at their first tool call, before touching a file — but it is real, and the sweep is one command.
- **If an agent died mid-edit, make a preservation commit before anything else.** You make it, not the implementer, explicitly labelled as preservation, with the body stating that nothing in it has been run or proven. That keeps the work, keeps it out of the evidence record, and leaves a clean tree so the next revert is safe.

## Messages to the maintainer

**Find every open question up front and ask them as one batch.** Before building, check the spec and the design against the code, and have the reviewer read the plan for privacy and data gaps, so the questions surface together. Decide whatever the record or the design already settles. Send the rest in one message; only a question that blocks all remaining work goes alone, at once. The maintainer steers from a phone and is the slowest resource in the loop, so an unasked question still costs the run's wall clock: ask as soon as the batch is complete, not at the end of the work package.

- **A mission session sends its questions to the workspace session as one message, never as an `AskUserQuestion` dialog.** A dialog parks the session: while one is open it processes nothing, including the answer.
- **Keep working while you wait,** on whatever the answers don't block. If no work remains that the answer does not block, say so in those words, "I am stopped until this is answered", so the message gets priority.
- **A blocker is the most urgent message, not the least** — especially when the lane cannot even be marked blocked and the package sits in `in_progress` looking like progress.
- **Never claim to be waiting on the maintainer without a message sent.** With no question sent you are not waiting, you are stopped.
- **Questions go in the message, not in a paragraph of prose.** One question per decision, numbered and answerable in one line, recommended option first, and each option says what it costs, what it risks and what it unblocks.
- **A finding that changes a requirement is a question, not a note.** Charter and spec findings that would alter what the product must do go in the batch like any other decision.

- Keep each message short; lead with the WP id; one WP per message unless summarizing.
- Questions are numbered and answerable in one line (yes/no or a choice), with your recommendation.
- Review message: `✅ WPxx <title> ready for review` + the implementer's SUMMARY + the reviewer's verdict in one line + anything in NOTES + `Approve / changes?`.
- On **approve:** move the WP to `approved`, follow the Spec Kitty accept/merge flow (rc9's `accept` refuses until the acceptance matrix, `kitty-specs/<mission>/acceptance-matrix.json`, is filled: record each criterion's verdict with `spec-kitty agent mission acceptance-verdict --mission <slug> --criterion <id> --result pass`), then remove the worktree as in AGENTS.md "Worktrees", including dropping its test database. rc9's accept path check also wants a `contracts/` folder in the mission; a mission with no contracts records `"contracts": "none"` plus `contracts_rationale` in its `meta.json`, which satisfies it (the waive flag does not).
- On **changes requested:** pass the feedback to a new `wp-implementer` in the same worktree; the WP goes back through the loop.
- Never merge to `main`, push, or open a PR without the maintainer's approval in this session.

## Context
- One feature per session. Keep subagent output out of your context: keep the reports, not their logs.
