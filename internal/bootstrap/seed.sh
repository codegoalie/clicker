# Shared by bootstrap.sh and base.sh: seed Claude first-run config and the
# keep-awake hooks. Optional $REPO_DIR marks that directory as trusted.
seed_claude_config() {
REPO_DIR="${REPO_DIR:-}" python3 - <<'PY'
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
repo = os.environ.get("REPO_DIR", "")

p = os.path.join(home, ".claude.json")
d = load(p)
d.update({"hasCompletedOnboarding": True, "theme": "dark", "bypassPermissionsModeAccepted": True})
if repo:
    d.setdefault("projects", {}).setdefault(repo, {})["hasTrustDialogAccepted"] = True
save(p, d)

os.makedirs(os.path.join(home, ".claude"), exist_ok=True)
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
}
