@AGENTS.md

# Main session
- Plan and orchestrate on Opus (`claude --model opus`). To run a feature's work packages in parallel, use the `orchestrate` skill (`.claude/skills/orchestrate/SKILL.md`); it spawns the `wp-implementer` (Sonnet) and `wp-reviewer` (Opus) subagents.
- Subagents in a worktree follow their own agent instructions, not the orchestrate skill.

# Compact instructions
When compacting, keep: the current goal, the active spec or work package path, files changed so far, decisions made in this session, open TODOs, and failing tests or lint errors with their messages. In the orchestrator session, also keep each active WP's id, worktree path and status, and any open questions to the maintainer. Drop exploration output, file listings, passing test output and subagent logs (keep only their reports).
