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

# git as a command: at the start of a line or after a separator, so a mention
# of git inside a string or a file name does not count.
git_cmd='(^|[;&|(])[[:space:]]*git[[:space:]][^;&|]*'

if grep -qE "${git_cmd}--no-verify" <<<"$command"; then
	deny "--no-verify skips the pre-commit hooks; fix what they report instead."
fi

# The folder the commit goes to: `git -C <dir>` before `commit`, else a leading
# `cd <dir>`, else the project root. A relative <dir> is read from the project root.
# shortcut: one cd or -C only, and a path without spaces; quote-free paths cover the worktrees.
commit_dir() {
	local dir
	dir=$(grep -oE "(^|[;&|(])[[:space:]]*git[[:space:]]+-C[[:space:]]+[^[:space:];&|]+[^;&|]*\bcommit\b" <<<"$command" |
		head -1 | sed -E 's/^.*git[[:space:]]+-C[[:space:]]+([^[:space:]]+).*$/\1/' || true)
	if [[ -z $dir ]]; then
		dir=$(sed -nE '1s/^[[:space:]]*cd[[:space:]]+([^[:space:];&|]+).*$/\1/p' <<<"$command")
	fi
	dir=${dir//\"/}
	dir=${dir//\'/}
	printf '%s' "${dir/#\~/$HOME}"
}

if grep -qE "${git_cmd}\bcommit\b" <<<"$command"; then
	project=${CLAUDE_PROJECT_DIR:-.}
	dir=$(commit_dir)
	if ! branch=$(git -C "$project" -C "${dir:-.}" branch --show-current 2>/dev/null); then
		deny "Cannot read the branch of ${dir:-$project}: run the commit from a git repository."
	fi
	case "$branch" in
	main) deny "Never commit on main: git fetch origin main && git checkout -b <type>/<slug> origin/main." ;;
	"") deny "Detached HEAD: reattach to a branch before committing (git reflog show HEAD -5)." ;;
	esac
fi
