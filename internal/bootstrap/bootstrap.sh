# clicker bootstrap. Parameters (REPO_URL, REPO_NAME, PROMPT) are assigned in a
# header prepended by the CLI. Runs in the sprite guest via `bash -s`.
set -euo pipefail

# Body is a function so bash has parsed it all before stdin (the script) is redirected.
main() {

CFG="$HOME/.config/clicker"
REPO_DIR="/home/sprite/work/$REPO_NAME"
mkdir -p "$CFG" "$HOME/work" "$HOME/.claude"
touch "$CFG/env"
# shellcheck disable=SC1091
source "$CFG/env"

# a. clone
if [ -n "${GH_TOKEN:-}" ]; then gh auth setup-git; fi
if [ ! -d "$REPO_DIR/.git" ]; then git clone "$REPO_URL" "$REPO_DIR"; fi

# b/c. seed claude config and keep-awake hooks
REPO_DIR="$REPO_DIR" python3 - <<'PY'
import json, os

def load(p):
    try:
        with open(p) as f:
            return json.load(f)
    except (FileNotFoundError, ValueError):
        return {}

def save(p, d):
    with open(p, "w") as f:
        json.dump(d, f, indent=2)

home = os.path.expanduser("~")
repo = os.environ["REPO_DIR"]

p = os.path.join(home, ".claude.json")
d = load(p)
d.update({"hasCompletedOnboarding": True, "theme": "dark", "bypassPermissionsModeAccepted": True})
d.setdefault("projects", {}).setdefault(repo, {})["hasTrustDialogAccepted"] = True
save(p, d)

p = os.path.join(home, ".claude", "settings.json")
d = load(p)
d["skipDangerousModePermissionPrompt"] = True
hooks = d.setdefault("hooks", {})
want = {
    "UserPromptSubmit": "mkdir -p ~/.config/clicker && touch ~/.config/clicker/busy",
    "Stop": "rm -f ~/.config/clicker/busy",
    "Notification": "rm -f ~/.config/clicker/busy",
}
for ev, cmd in want.items():
    groups = hooks.setdefault(ev, [])
    if not any(h.get("command") == cmd for g in groups for h in g.get("hooks", [])):
        groups.append({"hooks": [{"type": "command", "command": cmd}]})
save(p, d)
PY

# prompt (stored in a file, never interpolated into shell)
rm -f "$CFG/prompt" "$CFG/prompt.used"
if [ -n "$PROMPT" ]; then printf '%s' "$PROMPT" > "$CFG/prompt"; fi

# d. agent service script
cat > "$CFG/run-claude.sh" <<'RUN'
#!/bin/bash
# Runs inside tmux. The initial prompt is used once.
cd "$CLICKER_REPO_DIR"
if [ -s "$HOME/.config/clicker/prompt" ]; then
  p="$(cat "$HOME/.config/clicker/prompt")"
  mv "$HOME/.config/clicker/prompt" "$HOME/.config/clicker/prompt.used"
  exec claude --dangerously-skip-permissions "$p"
fi
exec claude --dangerously-skip-permissions
RUN
cat > "$CFG/agent.sh" <<'AGENT'
#!/bin/bash
# Usage: agent.sh [ensure]   (ensure = start the tmux session and exit)
CFG="$HOME/.config/clicker"
# shellcheck disable=SC1091
source "$CFG/env" 2>/dev/null
export CLICKER_REPO_DIR
cd "$CLICKER_REPO_DIR" || exit 1

if ! tmux has-session -t agent 2>/dev/null; then
  tmux new-session -d -s agent -x 200 -y 50 -c "$CLICKER_REPO_DIR" /bin/bash "$CFG/run-claude.sh"
fi
[ "${1:-}" = ensure ] && exit 0

# Sprites suspend ~30s after the last connection; renew a lease while claude is busy.
last=0
held=0
while tmux has-session -t agent 2>/dev/null; do
  now=$(date +%s)
  if [ -e "$CFG/busy" ]; then
    if [ $((now - last)) -ge 300 ]; then
      sprite-env keep-awake --for 15m >/dev/null 2>&1 && { last=$now; held=1; }
    fi
  elif [ "$held" = 1 ]; then
    sprite-env keep-awake --release >/dev/null 2>&1
    held=0; last=0
  fi
  sleep 20
done
AGENT
printf 'export CLICKER_REPO_DIR=%q\n' "$REPO_DIR" > "$CFG/repo.env"
grep -q repo.env "$CFG/env" || printf '%s\n' '[ -f "$HOME/.config/clicker/repo.env" ] && source "$HOME/.config/clicker/repo.env"' >> "$CFG/env"
chmod +x "$CFG/agent.sh" "$CFG/run-claude.sh"

# e. register service (idempotent)
tmux kill-session -t agent 2>/dev/null || true
sprite-env service delete agent >/dev/null 2>&1 || true
sprite-env service register agent --restart always --cwd "$REPO_DIR" -- /bin/bash "$CFG/agent.sh"
echo "clicker bootstrap done"
}
main </dev/null
