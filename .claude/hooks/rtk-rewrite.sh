#!/usr/bin/env bash
# PreToolUse hook: route a few noisy, read-only commands through RTK to shorten their output.
# Fails open: if jq or rtk is missing, or anything goes wrong, the command runs unchanged.
# Test and lint commands are never rewritten (their output must stay complete).
set -u
input=$(cat) || { echo '{}'; exit 0; }
command -v jq >/dev/null 2>&1 || { echo '{}'; exit 0; }
command -v rtk >/dev/null 2>&1 || { echo '{}'; exit 0; }
cmd=$(printf '%s' "$input" | jq -r '.tool_input.command // empty' 2>/dev/null) || { echo '{}'; exit 0; }

# Only simple commands (no pipes, chains, redirects or substitutions).
case "$cmd" in *'|'*|*'&'*|*';'*|*'>'*|*'<'*|*'$('*|*'`'*) echo '{}'; exit 0;; esac

# Never rewrite tests or linters.
if [[ "$cmd" =~ ^(make|go\ test|go\ tool|gotestsum|golangci-lint|npm|npx|tsc|eslint|prettier|terraform|tflint|checkov|tfsec|govulncheck|osv-scanner|gitleaks) ]]; then
  echo '{}'; exit 0
fi

# Allowlist of read-only commands RTK compresses well.
if [[ "$cmd" =~ ^(git\ (status|log|diff|show|branch|worktree)|ls|find|tree|cat|head|tail|jq|spec-kitty\ (status|agent\ tasks\ status))(\ |$) ]]; then
  printf '%s' "$input" | jq --arg c "rtk $cmd" \
    '{hookSpecificOutput: {hookEventName: "PreToolUse", updatedInput: (.tool_input + {command: $c})}}' 2>/dev/null || echo '{}'
  exit 0
fi
echo '{}'
