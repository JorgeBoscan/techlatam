#!/usr/bin/env bash
# PreToolUse hook: stop the ORCHESTRATOR from pulling long output into its own context.
#
# Context re-read is 97.6% of this project's token spend: every tool call re-sends the
# whole conversation, and whatever a command printed stays in it for every later turn.
# Subagents carry their own small context and return a short report, so the fix is to
# delegate rather than to read.
#
# Fails open: anything unexpected lets the command run unchanged.
# Only guards the main session. Subagents (implementer, reviewer, log-reader) read
# their own diffs and test output legitimately: Claude Code sets agent_id in the hook
# input only for a call made inside a subagent (checked on a real run, v1-43). A
# worktree under .worktrees/ is a lane and stays exempt as well; a single_branch
# mission's lane is the main checkout, so the agent_id check is what covers it.
set -u
input=$(cat) || { echo '{}'; exit 0; }
command -v jq >/dev/null 2>&1 || { echo '{}'; exit 0; }
cmd=$(printf '%s' "$input" | jq -r '.tool_input.command // empty' 2>/dev/null) || { echo '{}'; exit 0; }
[[ -z "$cmd" ]] && { echo '{}'; exit 0; }
agent=$(printf '%s' "$input" | jq -r '.agent_id // empty' 2>/dev/null) || { echo '{}'; exit 0; }
[[ -n "$agent" ]] && { echo '{}'; exit 0; }
case "$PWD" in *"/.worktrees/"*) echo '{}'; exit 0;; esac

deny() {
  printf '%s' "$input" | jq -n --arg r "$1" \
    '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $r}}'
  exit 0
}

# Test and lint suites: their output is long and the orchestrator does not need it.
if [[ "$cmd" =~ ^(make\ (test|lint|e2e)|go\ test|go\ tool\ gotestsum|golangci-lint\ run|npx?\ (test|vitest|playwright)|terraform\ test|checkov|tflint) ]]; then
  deny "Run suites through a subagent, not here. Spawn log-reader (haiku) for the output, or let wp-implementer/wp-reviewer run it in the lane — they carry their own context and return a short report. Reading it here parks the full output in the orchestrator's context for every later turn."
fi

# Whole-file and whole-diff reads.
if [[ "$cmd" =~ ^(cat|less|more)\  ]] || [[ "$cmd" =~ ^git\ diff($|\ ) && ! "$cmd" =~ (--stat|--name-only|--name-status|-s($|\ )) ]]; then
  deny "Don't read whole files or full diffs here. Use git diff --stat / --name-only for shape, grep -n for a specific line, or send a subagent for the content."
fi
echo '{}'
