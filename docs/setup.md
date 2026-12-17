# clicker setup

## 1Password service account

clicker reads secrets with `op read`. A service account avoids the desktop-app
approval prompt, so `clicker new` works unattended.

### Create it (works from the 1Password web app on a phone)

1. **Recommended:** create a dedicated vault named `clicker` and move (or copy) the
   `claude` item into it. A service account can only be scoped to whole
   vaults, so a dedicated vault keeps your other items out of reach.
   Service accounts can't access Private/personal vaults.
2. 1Password.com → Developer → Directory → **Service Accounts** → Create.
   - Name: `clicker`
   - Vault access: `clicker`, **read only**
3. Copy the service account token (`ops_…`). 1Password shows it only once; save it
   as a new item in your Private vault.

### Install it on this machine

```sh
mkdir -p ~/.config/clicker
umask 077
cat > ~/.config/clicker/op-service-account-token   # paste the token, Ctrl-D
chmod 600 ~/.config/clicker/op-service-account-token
```

clicker passes the token to `op` only, never to its own environment, and refuses
the file if it is readable by group or others. Override the path with
`CLICKER_OP_TOKEN_FILE`. If `OP_SERVICE_ACCOUNT_TOKEN` is already set, it is used
as-is.

### Point clicker at the item

The token item lives in the dedicated `clicker` vault. To use a different item:

```sh
export CLICKER_CLAUDE_TOKEN_REF='op://<vault>/<item>/<field>'
```

(The default is `op://clicker/claude/token`.) For private repos, also
add a fine-grained GitHub PAT, scoped to the repos you'll use, to the same vault
and set:

```sh
export CLICKER_GH_TOKEN_REF='op://clicker/github/token'
```

### Verify

```sh
OP_SERVICE_ACCOUNT_TOKEN="$(cat ~/.config/clicker/op-service-account-token)" \
  op read "$CLICKER_CLAUDE_TOKEN_REF" >/dev/null && echo ok
```

## Push notifications (ntfy)

Task Sprites push a phone notification when the agent finishes (`<task>: done`,
with an excerpt of its last message) or needs input (`<task>: needs input`).
Nothing is sent while someone is attached to the task's tmux session.

1. Install the ntfy app and subscribe to a long random topic on `https://ntfy.sh`.
2. In the `clicker` vault, create an item `ntfy` with a field `url` holding the
   full topic URL (e.g. `https://ntfy.sh/<random-topic>`). The topic is the
   secret: clicker never prints it and redacts it from output.
   The default ref is `op://clicker/ntfy/url`; override with `CLICKER_NTFY_REF`
   (an explicit ref that fails to read is an error; the default failing only
   prints `notifications disabled: ...`).
3. `clicker new ...` writes `NTFY_URL` into the Sprite's env file (never the base).
4. Check it: `clicker notify test <task>`.

Set `CLICKER_NOTIFY_EXCERPT=0` in the Sprite env to omit the message excerpt
from the push body.

Switching to self-hosted later: change the item's `url` to your server's topic
URL and, if it needs auth, set `CLICKER_NTFY_TOKEN_REF='op://clicker/ntfy/token'`
(sent as a Bearer token). Rebuild the base only to pick up hook changes
(`clicker base build`); URL changes apply to new tasks.

## Remote Control (opt-in, per task)

Claude Code Remote Control lets you continue a task's session from the Claude app
or claude.ai/code. It needs a full `claude auth login` (browser OAuth); the
setup-token is inference-only. OAuth refresh tokens rotate, so a login can't be
shared across Sprites: each task logs in on its own and the base never holds
`~/.claude/.credentials.json`.

```sh
clicker new <task> --repo <url> --remote   # normal bootstrap, then the flow below
clicker remote <task>                      # enable on an existing task
clicker remote <task> --off                # disable, log out, restart
```

`clicker remote` needs an interactive terminal the first time: it runs
`claude auth login` over `ssh -t`, prints a URL, and you paste the code back. It
then restarts the agent with `--remote-control` (the conversation resumes through
`--continue`), and prints and saves the session URL. Push notifications from that
task then carry a `Click:` header, so tapping one opens the session.

- It refuses while the agent is mid-turn (`busy` flag); `--force` overrides.
- Any agent restart after the first start resumes the latest conversation
  (`--continue`); the initial prompt is only used once.
- Forking a task (`--base <task>:<cp>`) strips the inherited login and remote
  flags; run `clicker remote` on the fork.
- `clicker remote` on an existing task also re-installs the current `agent.sh`,
  `notify.sh` and wake service (idempotent), so old tasks pick up changes.
- **Grace period.** A Sprite suspends ~30s after its last connection, which takes
  claude offline until the next wake. With Remote Control on,
  `agent.sh` holds a keep-awake lease while claude is busy and for
  `CLICKER_REMOTE_GRACE_MIN` minutes (default 30, set in the env file; applies on
  the next agent restart) after the last activity or the last wake. Without
  Remote Control the behaviour is unchanged (awake only while busy).
- **Wake link.** A small `wake` HTTP service (port 8099, `~/.config/clicker/wake.py`)
  is made public by `clicker remote` (`sprite update --public-service wake`) and
  made private again by `--off`. `GET https://wake--<task>--default--<org>.sprites.app/w/<key>`
  wakes the Sprite, starts a grace period and redirects to the session URL;
  anything else is a bare 404. The random per-task key (`~/.config/clicker/wake-key`,
  mode 600) is the only thing gating the public URL, so treat the full link as a
  secret: the CLI never prints the key, and the link is stored in `wake-url`.
  ntfy pushes use it as their `Click:` target (falling back to the session URL).
  Forks strip the key and link and keep the service private.
- **Dialogs.** After the `agent` tmux session is created (by the service or by
  `clicker attach`), a helper sends Escape for ~90s whenever the pane shows
  `enter to confirm · esc to close` (one-time version dialogs).
- **Auto-reconnect.** After a sleep, claude normally rejoins the same session by
  itself. If the session was ended or archived instead, the pane prints `Remote
  Control disconnected` (or `/rc failed`) and claude stays offline. `agent.sh`
  notices each new disconnect line and, when claude is idle and nobody is attached
  to tmux, runs `/remote-control` (confirming the `Enable Remote Control` dialog if
  it appears), then refreshes `remote-url`, since this can create a new session. At
  most one attempt per minute, giving up after 5 failures until the agent restarts.
  It also re-checks right after the wake link fires.
- `clicker ls` shows a REMOTE column (`-` for non-running Sprites, which are not woken).
