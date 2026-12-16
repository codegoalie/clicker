#!/bin/bash
# Runs inside tmux. The initial prompt is used once; later starts resume the
# latest conversation. Remote Control needs a claude.ai login, not the setup-token.
CFG="$HOME/.config/clicker"
cd "$CLICKER_REPO_DIR"
args=(--dangerously-skip-permissions)
if [ -e "$CFG/remote" ]; then
  unset CLAUDE_CODE_OAUTH_TOKEN
  args+=(--remote-control "$(hostname)")
fi
proj="$HOME/.claude/projects/$(pwd | sed 's/[^A-Za-z0-9]/-/g')"
if [ -e "$CFG/started" ]; then
  if compgen -G "$proj/*.jsonl" >/dev/null; then args+=(--continue); fi
else
  touch "$CFG/started"
  if [ -s "$CFG/prompt" ]; then
    p="$(cat "$CFG/prompt")"
    mv "$CFG/prompt" "$CFG/prompt.used"
    exec claude "${args[@]}" "$p"
  fi
fi
exec claude "${args[@]}"
