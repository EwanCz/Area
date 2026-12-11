#!/usr/bin/env bash
# PreToolUse hook on Bash: refuses a commit on main or on a detached HEAD, and
# any git command that skips the pre-commit hooks (core/branch-and-push.md).
# Input: the hook JSON on stdin; the command is in .tool_input.command.
set -euo pipefail

command=$(jq -r '.tool_input.command // empty')

deny() {
	jq -n --arg reason "$1" '{hookSpecificOutput: {hookEventName: "PreToolUse",
		permissionDecision: "deny", permissionDecisionReason: $reason}}'
	exit 0
}

if grep -qE '\bgit\b.*--no-verify' <<<"$command"; then
	deny "--no-verify skips the pre-commit hooks; fix what they report instead."
fi

if grep -qE '\bgit\b([^|;&]*)\bcommit\b' <<<"$command"; then
	# shortcut: reads the branch of the project root, not of a `cd` or `git -C` in the command.
	branch=$(git -C "${CLAUDE_PROJECT_DIR:-.}" branch --show-current 2>/dev/null || true)
	case "$branch" in
	main) deny "Never commit on main: git fetch origin main && git checkout -b <type>/<slug> origin/main." ;;
	"") deny "Detached HEAD: reattach to a branch before committing (git reflog show HEAD -5)." ;;
	esac
fi
