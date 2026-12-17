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
# A transcript for this repo means there is a conversation to resume (also after
# a restore, where `started` may not match the restored conversation).
if compgen -G "$proj/*.jsonl" >/dev/null; then
  touch "$CFG/started"
  rm -f "$CFG/prompt"
  args+=(--continue)
elif [ ! -e "$CFG/started" ]; then
  touch "$CFG/started"
  if [ -s "$CFG/prompt" ]; then
    p="$(cat "$CFG/prompt")"
    mv "$CFG/prompt" "$CFG/prompt.used"
    exec claude "${args[@]}" "$p"
  fi
fi
exec claude "${args[@]}"
