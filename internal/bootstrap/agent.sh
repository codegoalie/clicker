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

# Remote Control sessions get archived by claude.ai while the Sprite sleeps past
# its grace period; claude then prints "Remote Control disconnected" and never
# reconnects. Running /remote-control and confirming the dialog revives it.
rc_pane() { tmux capture-pane -pt agent -S -300 2>/dev/null; }

# True when the newest Remote Control status line in the pane is a disconnect.
rc_disconnected() {
  rc_pane | awk '
    /Remote Control disconnected|\/rc failed/ { d = NR }
    /\/remote-control is active/ { a = NR }
    END { exit !(d > a) }'
}

rc_url() { rc_pane | grep -o 'https://claude\.ai/code/session_[A-Za-z0-9_-]*' | tail -n1; }

# One reconnect attempt. Returns 0 if the pane no longer shows a disconnect.
rc_reconnect() {
  local before i ok=1 url
  before=$(rc_url)
  tmux send-keys -t agent -l '/remote-control'
  tmux send-keys -t agent Enter
  for i in 1 2 3 4 5 6 7 8 9 10; do
    if rc_pane | grep -q 'Enable Remote Control'; then ok=0; break; fi
    sleep 1
  done
  if [ "$ok" != 0 ]; then
    echo "agent.sh: remote reconnect: dialog did not appear" >&2
    tmux send-keys -t agent C-u
    return 1
  fi
  tmux send-keys -t agent Enter
  for i in 1 2 3 4 5 6 7 8; do
    sleep 2
    rc_disconnected || break
  done
  if rc_disconnected; then return 1; fi
  url=$(rc_url)
  if [ -n "$url" ] && [ "$url" != "$before" ]; then
    printf '%s\n' "$url" > "$CFG/remote-url.tmp" && mv "$CFG/remote-url.tmp" "$CFG/remote-url"
  fi
  return 0
}

rc_last=0
rc_fails=0
rc_check() {
  [ -e "$CFG/remote" ] || return 0
  [ "$rc_fails" -ge 5 ] && return 0
  [ -e "$CFG/busy" ] && return 0
  [ $(( $(date +%s) - rc_last )) -ge 60 ] || return 0
  [ -z "$(tmux list-clients -t agent 2>/dev/null)" ] || return 0
  rc_disconnected || { rc_fails=0; return 0; }
  rc_last=$(date +%s)
  echo "agent.sh: remote control disconnected; reconnecting" >&2
  if rc_reconnect; then
    rc_fails=0; echo "agent.sh: remote control reconnected" >&2
  else
    rc_fails=$((rc_fails + 1)); echo "agent.sh: remote reconnect failed ($rc_fails/5)" >&2
  fi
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
  rc_check
  # Sleep ~20s, but re-check promptly when the wake link fires.
  w=$(mtime "$CFG/wake")
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    sleep 2
    [ "$(mtime "$CFG/wake")" != "$w" ] && { sleep 5; break; }
  done
done
