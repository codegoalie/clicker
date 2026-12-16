# Merge ~/.claude/settings.sync.json into ~/.claude/settings.json.
# Synced keys overwrite; all other existing keys (hooks, ...) are kept.
import json, os

def load(p):
    try:
        with open(p) as f:
            return json.load(f)
    except (FileNotFoundError, ValueError):
        return {}

d = os.path.join(os.path.expanduser("~"), ".claude")
os.makedirs(d, exist_ok=True)
cur = load(os.path.join(d, "settings.json"))
cur.update(load(os.path.join(d, "settings.sync.json")))
with open(os.path.join(d, "settings.json"), "w") as f:
    json.dump(cur, f, indent=2)
