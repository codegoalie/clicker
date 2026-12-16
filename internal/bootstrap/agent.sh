#!/bin/bash
# Usage: agent.sh [ensure|dismiss]
#   ensure  = start the tmux session and exit
#   dismiss = (internal) clear one-time claude dialogs for ~90s
CFG="$HOME/.config/clicker"
# shellcheck disable=SC1091
source "$CFG/env" 2>/dev/null
export CLICKER_REPO_DIR
cd "$CLICKER_REPO_DIR" || exit 1

if [ "${1:-}" = dismiss ]; then
  # One-time version dialogs ("enter to confirm · esc to close") block the
  # session; Escape closes them. Touch nothing else.
  end=$((SECONDS + 90))
  while [ "$SECONDS" -lt "$end" ]; do
    if tmux capture-pane -pt agent 2>/dev/null | grep -q 'enter to confirm · esc to close'; then
      tmux send-keys -t agent Escape
    fi
    sleep 3
  done
  exit 0
fi

if ! tmux has-session -t agent 2>/dev/null; then
  tmux new-session -d -s agent -x 200 -y 50 -c "$CLICKER_REPO_DIR" /bin/bash "$CFG/run-claude.sh"
  setsid nohup /bin/bash "$CFG/agent.sh" dismiss >/dev/null 2>&1 </dev/null &
fi
[ "${1:-}" = ensure ] && exit 0

# A (re)start means someone wants this task: begin a grace period.
touch "$CFG/wake"

mtime() { stat -c %Y "$1" 2>/dev/null || echo 0; }

# Sprites suspend ~30s after the last connection and services don't prevent it.
# Hold a keep-awake lease while claude is busy and, with Remote Control, for a
# grace period after the last activity or wake so a phone can still reach it.
need() {
  local now=$1
  if [ -e "$CFG/busy" ]; then touch "$CFG/last-active"; return 0; fi
  [ -e "$CFG/remote" ] || return 1
  local a b m grace
  a=$(mtime "$CFG/last-active"); b=$(mtime "$CFG/wake")
  m=$(( a > b ? a : b ))
  grace=${CLICKER_REMOTE_GRACE_MIN:-30}
  [ "$now" -lt $(( m + grace * 60 )) ]
}

last=0
held=0
while tmux has-session -t agent 2>/dev/null; do
  now=$(date +%s)
  if need "$now"; then
    if [ $((now - last)) -ge 300 ]; then
      sprite-env keep-awake --for 15m >/dev/null 2>&1 && { last=$now; held=1; }
    fi
  elif [ "$held" = 1 ]; then
    sprite-env keep-awake --release >/dev/null 2>&1
    held=0; last=0
  fi
  sleep 20
done
