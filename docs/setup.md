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
and set the following. It also authenticates `gh` inside tasks; without it `gh` is
unauthenticated:

```sh
export CLICKER_GH_TOKEN_REF='op://clicker/github/token'
```

### Verify

```sh
OP_SERVICE_ACCOUNT_TOKEN="$(cat ~/.config/clicker/op-service-account-token)" \
  op read "$CLICKER_CLAUDE_TOKEN_REF" >/dev/null && echo ok
```

## Termux (Android)

Running clicker from a phone. Verified on a Pixel 9a, December 2026.

### Install Termux

Use the F-Droid (or GitHub) build, not the Google Play build. The Play build
targets a recent Android SDK, so it can only start programs through
`/system/bin/linker64`. As a result:

- The 1Password CLI (`op`, shipped only as a static non-PIE Linux binary) fails
  with `has unexpected e_type: 2`, even under proot.
- Go binaries built without cgo receive their own path as the first argument
  (clicker reports `unknown command "/data/.../clicker"`).

The F-Droid build (target SDK 28) runs both. Play Protect warns that its APK is
unsafe because it targets an old SDK; that is expected. Switching builds means
uninstalling the Play one, which deletes all Termux data.

Do a full upgrade before installing anything, or new packages can fail to link
(e.g. openssh with `library "libcrypto.so.4" not found`):

```sh
yes | pkg upgrade -y -o Dpkg::Options::=--force-confnew
pkg install openssh proot unzip
```

Run `termux-wake-lock`, and allow Termux to always run in the background when
Android asks. Otherwise Android kills Termux processes (including SSH sessions)
when Termux leaves the foreground.

### Install clicker

Install the update script once:

```sh
curl -fL -o $PREFIX/bin/clicker-update https://raw.githubusercontent.com/codegoalie/clicker/main/scripts/clicker-update
chmod +x $PREFIX/bin/clicker-update
```

Then run it to install clicker, and again whenever you want to update:

```sh
clicker-update
```

It downloads the latest build of `main` from the `termux-latest` prerelease and
replaces `$PREFIX/bin/clicker` only if the download runs.

To update from the home screen, install the Termux:Widget app from the same
source as Termux (F-Droid and GitHub builds are signed differently), then add a
shortcut:

```sh
mkdir -p ~/.shortcuts && chmod 700 ~/.shortcuts
printf '#!%s/bin/sh\nexec clicker-update\n' "$PREFIX" > ~/.shortcuts/clicker-update
chmod +x ~/.shortcuts/clicker-update
```

Add the Termux:Widget widget to the home screen and tap `clicker-update`. If the
widget is already there, tap its refresh button first.

To run unmerged changes, build on another machine instead: Termux's Go may be
older than `go.mod` requires. clicker does no networking of its own, so a plain
Linux build works.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o clicker ./cmd/clicker
```

Copy it to `$PREFIX/bin/` on the phone and `chmod +x` it.

### SSH key for Sprites

Generate a separate key on the phone and point sprites.dev at it:

```sh
ssh-keygen -t ed25519 -C clicker-phone -f ~/.ssh/id_ed25519_sprites
printf 'Host sprites.dev\n  IdentityFile ~/.ssh/id_ed25519_sprites\n  IdentitiesOnly yes\n' >> ~/.ssh/config
ssh <org>@sprites.dev sprite list
```

The first connection with a new key prints a code and
`Open: https://sprites.dev/auth/device`, then waits up to 120 seconds. Approve
the code in a browser. Another device is easiest; with the phone's browser,
Termux must be allowed to run in the background or the wait is killed. There is
no dashboard page for adding keys.

### 1Password CLI

Download the linux arm64 zip from 1Password
(`https://cache.agilebits.com/dist/1P/op2/pkg/v<version>/op_linux_arm64_v<version>.zip`),
unzip `op` into `~/.local/op/`, and put this wrapper at `$PREFIX/bin/op`
(`chmod +x`):

```sh
#!/data/data/com.termux/files/usr/bin/sh
export PROOT_NO_SECCOMP=1
export SSL_CERT_FILE=$PREFIX/etc/tls/cert.pem
exec proot --kill-on-exit -b $PREFIX/etc/resolv.conf:/etc/resolv.conf $HOME/.local/op/op "$@"
```

- `PROOT_NO_SECCOMP=1`: without it each call took about 3 minutes.
- `SSL_CERT_FILE`: points Go at Termux's CA bundle.
- `-b .../resolv.conf`: Android has no `/etc/resolv.conf`, so without the bind
  `op` looks up DNS on `[::1]:53` and fails.
- `--kill-on-exit`: `op` starts a background `op daemon` on every call and proot
  waits for all its processes to exit, so without this `op read` never returns.
  `OP_CACHE=false` and `--cache=false` do not stop the daemon.

### Service account token

Pasting into `cat >` echoes the token and leaves it in Termux's scrollback. Use
this instead:

```sh
mkdir -p ~/.config/clicker
read -rs t; printf '%s' "$t" > ~/.config/clicker/op-service-account-token; echo "saved ${#t} chars"; unset t
chmod 600 ~/.config/clicker/op-service-account-token
```

Paste with long-press → Paste, then press Enter once. `saved 0 chars` means the
paste did not land.

### Configure and check

Set `CLICKER_ORG` and the `*_REF` variables (see
[Configuration](../README.md#configuration)) in `~/.bashrc`. Check with
`clicker ls` and the [Verify](#verify) command above.

## Per-repo setup

To give tasks tools your repo needs, commit a script at `.clicker/setup.sh`.
`clicker new` runs it in the Sprite after cloning the repo and before starting
Claude. A repo without the file is unaffected.

- It runs as `bash .clicker/setup.sh` (no executable bit needed) from the repo
  root, with no stdin.
- It is stopped after 10 minutes.
- A failure or timeout does not fail `clicker new`: it prints a warning with the
  exit code (124 for a timeout) and starts Claude anyway.
- It runs on every `clicker new`, including forks with `--base <task>:<cp>` where
  the repo and earlier installs are already there, so it must be idempotent.
- It has the task's environment, so it can read the task's credentials, such as
  `GH_TOKEN` and the Claude token.
- It is read from the cloned checkout, normally the default branch, so push it
  there for it to take effect. A fork uses the copy already on its disk.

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

## Logs, checkpoints and restore

```sh
clicker logs <task> [-n 200]        # the agent's recent screen history (tmux scrollback)
clicker logs <task> --service [-n]  # the agent service log: guard events, reconnects, crashes
clicker checkpoint <task> [name]    # default name cp-YYYYMMDD-HHMMSS (UTC)
clicker checkpoints <task>          # NAME and CREATED, newest first
clicker restore <task> <checkpoint> [--yes] [--force]
```

- `logs` redacts Claude tokens, the ntfy URL and the task's wake key/link from its
  output (the whole output is redacted before it is written). `--service` reads
  the control plane, so it does not wake a suspended task. The screen mode needs a
  live `agent` tmux session and wakes the Sprite.
- `checkpoint` names may use letters, digits, `_`, `.` and `-`. It prints the exact
  `clicker restore` command for the new checkpoint.
- **Restore** replaces the *whole* filesystem and restarts services: files **and the
  Claude conversation** go back to the checkpoint. It only works on Sprites labelled
  `clicker`, refuses unknown checkpoints before changing anything, refuses while the
  agent is mid-turn (`--force` overrides) and asks `[y/N]` unless `--yes`.
  - It first takes a safety checkpoint `pre-restore-YYYYMMDD-HHMMSS` (aborting if
    that fails), then stops the agent (so claude cannot rotate the token after
    the copy below is taken; if it gives up before the restore itself, it starts
    the agent again) and prints the command to undo the restore at the end.
  - **Secrets and identity are kept, not rolled back.** A checkpoint holds old
    copies, and the OAuth refresh token in `~/.claude/.credentials.json` rotates on
    use, so a restored one is dead. Before restoring, clicker reads `env`,
    `.credentials.json`, `remote`, `remote-url`, `wake-key` and `wake-url` into
    local memory only (never disk, logs or arguments). After the restore it stops
    the agent service and tmux session first (so claude never runs with the old
    credentials), deletes those paths, puts the current ones back with their modes
    (files that did not exist before stay absent), clears a stale `busy` flag,
    re-installs the current guest scripts (as `clicker remote` does), restores the
    wake service's public/private setting and starts the agent, which resumes
    the restored conversation with `--continue` when there is one. Putting the
    files back is retried; if it still fails, the error names the safety checkpoint.
    The Sprite's labels, URL access and network policy are not part of checkpoints
    and are untouched.
  - If clicker is killed in the window between the restore and putting the files
    back, the in-memory copy is lost; use the safety checkpoint (`clicker restore
    <task> pre-restore-... --use-checkpoint-credentials`) or log in again.
  - **`--use-checkpoint-credentials`** skips saving and putting back: the
    checkpoint's own env, login and remote/wake files stay in place (the wake
    service becomes public iff `wake-url` exists afterwards). Use it to roll back
    to a safety checkpoint after a failed restore or a killed CLI: the live Sprite
    then holds old or missing credentials, and a plain `restore` would carry those
    over the good ones in the safety checkpoint. Every failure message after the
    restore has begun prints the rollback command with this flag; the success-path
    undo hint does not use it, since the live credentials are good then.
  - **Hold file.** Every checkpoint clicker takes of a task (`new`'s `initial`,
    `checkpoint`, the `pre-restore` one) contains `~/.config/clicker/hold`, which is
    removed from the live Sprite right after. `agent.sh` (service and `ensure`
    paths) waits, up to 5 minutes, while the hold exists before creating the tmux
    session, so a restored or forked Sprite never starts claude on the
    checkpoint's old login: `restore` removes the hold only after the current
    credentials are verified and the scripts re-installed, and `bootstrap.sh`
    removes it after `clicker new --base <task>:<cp>` has stripped inherited logins.
    A Sprite killed mid-restore therefore sits holding. Checkpoints taken before
    this change have no hold (and an old `agent.sh`), so a restore or fork from them
    can still start claude on their old login briefly.

## Max-awake guard

`busy` (set when a prompt is submitted, removed by the Stop hook) holds the
keep-awake lease, so a stalled agent would bill forever. `agent.sh` therefore
releases the lease when either limit is hit (set in the Sprite's env file; read
on every pass, `0` disables):

| Setting | Default | Meaning |
|---|---|---|
| `CLICKER_STALL_MIN` | 120 | busy, but no `~/.claude/projects/**/*.jsonl` (including subagents) written for this long |
| `CLICKER_MAX_TURN_MIN` | 720 | the turn has been busy this long in total |

Baselines also include the mtime of `~/.config/clicker/wake`, so waking the task
through the wake link or restarting the agent, or submitting a new prompt, gives a
fresh allowance. When a limit is hit the task stops counting as busy (`last-active`
is not touched, `busy` is not removed, the remote grace period still applies as
usual), `agent.sh` logs one line (visible in `clicker logs <task> --service`) and
sends exactly one push, `<task>: paused`, giving the reason and `clicker attach
<task>`. Suspending only freezes the work; it continues when someone attaches. A
stall pause clears when the transcript advances again; a max-turn pause does not
(a runaway turn that keeps writing stays paused) and clears only on a new prompt, a
wake or an attached client. Time the Sprite spent
suspended is not counted against the limits, and a paused task is never re-flagged
for having slept.
