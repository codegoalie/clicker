#!/bin/bash
# Claude hook: push a notification via ntfy. Reads hook JSON on stdin.
# Usage: notify.sh [test | paused <reason>]. Always exits 0 unless CLICKER_NOTIFY_SYNC=1 and the send fails.
# shellcheck disable=SC1091
source "$HOME/.config/clicker/env" 2>/dev/null
[ -n "${NTFY_URL:-}" ] || exit 0

task="$(hostname)"
attach="clicker attach $task"
title="" prio="default" tags="" body=""

if [ "${1:-}" = test ]; then
  title="$task: test"; tags="test_tube"
  body="$(printf 'clicker notification test\n\n%s' "$attach")"
elif [ "${1:-}" = paused ]; then
  # Sent by agent.sh's max-awake guard. Nobody attached means nobody is watching.
  [ -z "$(tmux list-clients -t agent 2>/dev/null)" ] || exit 0
  title="$task: paused"; tags="zzz"
  body="$(printf '%s\n\n%s' "${2:-the agent was paused}" "$attach")"
else
  # Someone is attached: they are watching, so no push.
  [ -z "$(tmux list-clients -t agent 2>/dev/null)" ] || exit 0
  input="$(cat)"
  parsed="$(printf '%s' "$input" | CLICKER_NOTIFY_EXCERPT="${CLICKER_NOTIFY_EXCERPT:-1}" python3 -c '
import json, os, re, sys
try:
    d = json.load(sys.stdin)
except Exception:
    sys.exit(0)
ev = d.get("hook_event_name", "")
if ev == "Stop":
    ex = ""
    if os.environ.get("CLICKER_NOTIFY_EXCERPT") != "0":
        try:
            # Stop carries the final message itself; the transcript may not be flushed yet.
            last = d.get("last_assistant_message") or ""
            if not last.strip():
              with open(d.get("transcript_path", "")) as f:
                  for line in f:
                      try:
                          e = json.loads(line)
                      except ValueError:
                          continue
                      if e.get("type") != "assistant":
                          continue
                      c = (e.get("message") or {}).get("content")
                      if isinstance(c, str):
                          t = c
                      else:
                          t = "".join(b.get("text", "") for b in c or [] if isinstance(b, dict) and b.get("type") == "text")
                      if t.strip():
                          last = t
            ex = re.sub(r"\s+", " ", last).strip()[:280]
        except Exception:
            ex = ""
    print("Stop"); print("done"); print(ex)
elif ev == "Notification":
    if d.get("notification_type") == "idle_prompt":
        sys.exit(0)
    print("Notification"); print("needs input"); print(re.sub(r"\s+", " ", d.get("message", "")).strip())
')"
  [ -n "$parsed" ] || exit 0
  event="$(printf '%s\n' "$parsed" | sed -n 1p)"
  what="$(printf '%s\n' "$parsed" | sed -n 2p)"
  text="$(printf '%s\n' "$parsed" | sed -n '3,$p')"
  title="$task: $what"
  if [ "$event" = Notification ]; then prio=high; tags=bell; else tags=white_check_mark; fi
  if [ -n "$text" ]; then body="$(printf '%s\n\n%s' "$text" "$attach")"; else body="$attach"; fi
fi

send() {
  local args=(-fsS -m 5 -H "Title: $title" -H "Priority: $prio" -H "Tags: $tags")
  [ -z "${NTFY_TOKEN:-}" ] || args+=(-H "Authorization: Bearer $NTFY_TOKEN")
  # Tapping the push opens the wake link (which wakes the Sprite, then redirects
  # to the Remote Control session), else the session itself.
  local url
  url="$(cat "$HOME/.config/clicker/wake-url" 2>/dev/null)"
  [ -n "$url" ] || url="$(cat "$HOME/.config/clicker/remote-url" 2>/dev/null)"
  [ -z "$url" ] || args+=(-H "Click: $url")
  printf '%s' "$body" | curl "${args[@]}" --data-binary @- "$NTFY_URL"
}

if [ "${CLICKER_NOTIFY_SYNC:-}" = 1 ]; then
  send >/dev/null || exit 1
  exit 0
fi
( send >/dev/null 2>&1 ) &
exit 0
