#!/usr/bin/env bash
# PostToolUse hook on Edit|Write: formats an edited Go file, as the pre-commit
# gofmt hook and the CI expect. Input: the hook JSON on stdin.
set -euo pipefail

file=$(jq -r '.tool_input.file_path // empty')
[[ "$file" == *.go && -f "$file" ]] || exit 0
gofmt -w "$file"
