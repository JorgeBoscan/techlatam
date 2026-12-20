#!/usr/bin/env bash
# Tests for orchestrator-output-guard.sh with sample PreToolUse inputs.
# Run from anywhere: .claude/hooks/orchestrator-output-guard_test.sh
set -u
hook="$(cd "$(dirname "$0")" && pwd)/orchestrator-output-guard.sh"
fail=0

# expect <want: deny|allow> <name> <json>; runs from a non-worktree directory.
expect() {
  local got
  got=$(cd / && printf '%s' "$3" | "$hook" | jq -r '.hookSpecificOutput.permissionDecision // "allow"')
  if [[ "$got" != "$1" ]]; then echo "FAIL $2: want $1, got $got"; fail=1; else echo "ok   $2"; fi
}

main='{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"make test"}}'
sub='{"hook_event_name":"PreToolUse","tool_name":"Bash","agent_id":"a1b2c3","agent_type":"wp-implementer","tool_input":{"command":"make test"}}'
sub_cat='{"agent_id":"a1b2c3","tool_input":{"command":"cat go.mod"}}'
main_cat='{"tool_input":{"command":"cat go.mod"}}'
main_stat='{"tool_input":{"command":"git diff --stat"}}'
empty_agent='{"agent_id":"","tool_input":{"command":"go test ./..."}}'

expect deny  "main session: suite"            "$main"
expect allow "subagent: suite"                "$sub"
expect deny  "main session: whole-file read"  "$main_cat"
expect allow "subagent: whole-file read"      "$sub_cat"
expect allow "main session: diff --stat"      "$main_stat"
expect deny  "empty agent_id counts as main"  "$empty_agent"
expect allow "malformed input fails open"     'not json'

exit "$fail"
