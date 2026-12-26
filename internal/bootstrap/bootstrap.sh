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

# b/c. seed claude config and keep-awake hooks (seed.sh is prepended)
REPO_DIR="$REPO_DIR" seed_claude_config
install_notify

# prompt (stored in a file, never interpolated into shell)
rm -f "$CFG/prompt" "$CFG/prompt.used" "$CFG/started"
if [ -n "$PROMPT" ]; then printf '%s' "$PROMPT" > "$CFG/prompt"; fi

# d. agent service scripts (agent.sh, run-claude.sh, wake.py) and the wake link
install_agent_files
install_wake
printf 'export CLICKER_REPO_DIR=%q\n' "$REPO_DIR" > "$CFG/repo.env"
grep -q repo.env "$CFG/env" || printf '%s\n' '[ -f "$HOME/.config/clicker/repo.env" ] && source "$HOME/.config/clicker/repo.env"' >> "$CFG/env"

update_claude

# Per-repo setup, before claude starts. Runs on every new task, including forks
# that already have the repo, so the script must be idempotent. Never fatal.
if [ -f "$REPO_DIR/.clicker/setup.sh" ]; then
  echo "running .clicker/setup.sh"
  rc=0
  (cd "$REPO_DIR" && timeout --kill-after=10 600 bash .clicker/setup.sh </dev/null) || rc=$?
  if [ "$rc" -ne 0 ]; then
    echo "warning: .clicker/setup.sh failed (exit $rc), continuing" >&2
  fi
fi

# e. register service (idempotent)
tmux kill-session -t agent 2>/dev/null || true
sprite-env service delete agent >/dev/null 2>&1 || true
# A fork of a checkpoint carries $CFG/hold; inherited logins are stripped by now.
rm -f "$CFG/hold"
sprite-env service register agent --restart always --cwd "$REPO_DIR" -- /bin/bash "$CFG/agent.sh"
echo "clicker bootstrap done"
}
main </dev/null
