# clicker base provisioning. Runs in the base sprite guest via `bash -s`.
# Idempotent. seed.sh is prepended by the CLI.
set -euo pipefail

main() {
mkdir -p "$HOME/.claude" "$HOME/.config/clicker" "$HOME/work"

# CLI tools the user's CLAUDE.md expects.
if ! command -v pnpm >/dev/null 2>&1; then
  corepack enable pnpm 2>/dev/null || sudo corepack enable pnpm 2>/dev/null || npm i -g pnpm
fi
if ! command -v rg >/dev/null 2>&1; then
  sudo apt-get update -qq >/dev/null 2>&1 || true
  sudo apt-get install -y ripgrep
fi
if ! command -v ast-grep >/dev/null 2>&1; then
  npm i -g @ast-grep/cli || sudo npm i -g @ast-grep/cli
fi

seed_claude_config
install_notify
update_claude

# Plugins named in the synced settings. Failures are warnings.
SYNC="$HOME/.claude/settings.sync.json"
if [ -f "$SYNC" ]; then
  python3 - "$SYNC" <<'PY' | while IFS="$(printf '\t')" read -r kind arg; do
import json, sys
d = json.load(open(sys.argv[1]))
for m in d.get("extraKnownMarketplaces", {}).values():
    s = m.get("source", {})
    ref = s.get("repo") or s.get("url") or s.get("path")
    if ref:
        print("marketplace\t" + ref)
plugins = [n for n, on in d.get("enabledPlugins", {}).items() if on is True]
# The official marketplace is built in to Claude Code locally but not declared
# in settings, so a fresh guest must add it explicitly.
if any(n.endswith("@claude-plugins-official") for n in plugins):
    print("marketplace\tanthropics/claude-plugins-official")
for n in plugins:
    print("plugin\t" + n)
PY
    case "$kind" in
      marketplace) claude plugin marketplace add "$arg" </dev/null || echo "warning: marketplace add $arg failed" >&2 ;;
      plugin) claude plugin install "$arg" </dev/null || echo "warning: plugin install $arg failed" >&2 ;;
    esac
  done
fi

echo "== versions"
for t in "pnpm -v" "ast-grep --version" "rg --version" "gh --version" "git --version" \
         "tmux -V" "claude --version" "node -v" "go version" "python3 --version"; do
  printf '%s: ' "${t%% *}"; ( $t 2>&1 | head -1 ) || echo MISSING
done
echo "clicker base provisioning done"
}
main </dev/null
