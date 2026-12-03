@AGENTS.md

# Main session
- Plan and orchestrate on Opus (`claude --model opus`). To run a feature's work packages in parallel, use the `orchestrate` skill (`.claude/skills/orchestrate/SKILL.md`); it spawns the `wp-implementer` (Sonnet) and `wp-reviewer` (Opus) subagents.
- Subagents in a worktree follow their own agent instructions, not the orchestrate skill.

# Compact instructions
Keep as little as possible: mission slug, each active work package's id and lane, open questions to the maintainer, and the one failing test or lint error with its message. **Everything else is on disk** — `spec-kitty status`, the work package files and the event log reconstruct the rest, so retaining it only makes every later turn cost more. Drop exploration output, file listings, diffs, passing test output, subagent logs and reports, and any decision already written to `docs/DECISIONS.md` or a handover file.
