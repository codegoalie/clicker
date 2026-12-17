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
# A first start with an initial prompt always begins a fresh conversation (also
# on a fork that inherited a transcript); the prompt is never discarded unused.
# Otherwise a transcript for this repo means there is a conversation to resume
# (also after a restore, where `started` may not match it).
if [ ! -e "$CFG/started" ] && [ -s "$CFG/prompt" ]; then
  touch "$CFG/started"
  p="$(cat "$CFG/prompt")"
  mv "$CFG/prompt" "$CFG/prompt.used"
  exec claude "${args[@]}" "$p"
fi
touch "$CFG/started"
if compgen -G "$proj/*.jsonl" >/dev/null; then args+=(--continue); fi
exec claude "${args[@]}"
