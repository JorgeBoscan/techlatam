#!/usr/bin/env bash
# Status line: model, git branch and context use (when Claude Code provides it).
input=$(cat)
command -v jq >/dev/null 2>&1 || { echo "Claude"; exit 0; }
model=$(printf '%s' "$input" | jq -r '.model.display_name // .model.id // "Claude"' 2>/dev/null)
dir=$(printf '%s' "$input" | jq -r '.workspace.current_dir // .cwd // "."' 2>/dev/null)
pct=$(printf '%s' "$input" | jq -r '.context_window.used_percentage // .context.used_percentage // empty' 2>/dev/null)
branch=$(git -C "$dir" branch --show-current 2>/dev/null)
out="$model"
[ -n "$branch" ] && out="$out · $branch"
[ -n "$pct" ] && out="$out · context ${pct}%"
echo "$out"
