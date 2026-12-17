# Phase 0 spike — Sprites 2 findings (2026-12-16)

Sprites `spike` and `spike-fork`, checkpoint `base-v0`.
Control plane: `ssh <org>@sprites.dev …`; guest: `ssh <sprite>--default--<org>@sprites.dev`.

| # | Question | Result |
|---|---|---|
| 1 | Create a Sprite | ✅ `sprite create` ~3.7 s. Default: Ubuntu 26.04, 8 CPU / 8 GB / 100 GB, user `sprite`. |
| 2 | Preinstalled tools | ✅ `claude` 2.1.286, `codex`, `gemini`, `tmux`, `git`, `gh`, node/go/python via mise. No install step needed. |
| 3 | Subscription token, headless | ✅ `CLAUDE_CODE_OAUTH_TOKEN` works for `claude -p`. Strip whitespace: the 1Password value has stray whitespace. |
| 4 | Agent survives disconnect | ✅ tmux started by a registered **service** keeps running and is restarted on wake. |
| 5 | Idle behavior | ⚠️ Services and background processes do **not** keep a Sprite awake. It suspended ~30 s after the last exec and froze the agent. Fix: renew `sprite-env keep-awake --for 15m` from inside while the agent is busy, or create with `--no-auto-idle`. |
| 6 | SSH attach UX | ⏳ Needs a human at a real terminal: `ssh -t spike--default--<org>@sprites.dev tmux attach -t rc`. |
| 7 | Remote Control | ❌ with the setup-token: "Long-lived tokens … are limited to inference-only. Run `claude auth login` to use Remote Control." Needs a full interactive login. |
| 8 | Checkpoint / fork | ✅ checkpoint 0.7 s, fork 1.7 s. The fork keeps files (including `~/.config/clicker/env`) and service definitions; services start on boot. |
| 9 | Egress policy | ⏳ not tested yet. |
| 10 | Connectors | ⚠️ They are an HTTP gateway (`http://sprite.internal/v1/gateway/...`) for API calls. They can't hand a token to `claude` or `git`. Use env files for now. |

## First-run config Claude needs (headless launch)

- `~/.claude.json`: `hasCompletedOnboarding: true`, `theme`, and
  `projects[<dir>].hasTrustDialogAccepted: true`.
- `~/.claude/settings.json`: `skipDangerousModePermissionPrompt: true`.

## Secret delivery that worked

Pipe the value over guest SSH stdin into a 0600 file, so it never appears on a
command line:
`op read 'op://clicker/claude/token' | tr -d '[:space:]' | ssh <guest> 'umask 077; …> ~/.config/clicker/env'`.
No secret-env feature for Sprites is documented (`secret_env_names` exists in the
API response but isn't documented).

## Remote Control auth: shared login across forks (option 1) — FAILED

Test (2026-12-16): ran `claude auth login` on the base, checkpointed it as `base-v1`
and forked it into `spike-a` and `spike-b`.

- Remote Control was active on both forks at first ("/remote-control is active").
  The access token is valid for 480 min.
- Forced a refresh on A (expiresAt set in the past): it worked, and **the refresh
  token rotated**.
- Forced a refresh on B, which still held the old refresh token:
  `Failed to authenticate: OAuth session expired and could not be refreshed`.
  B's credentials were wiped (`loggedIn: false`).
- A stayed valid and could refresh again after B's failed reuse, so there is no
  family-wide revocation.

Conclusion: a login can't be shared across forks. Every fork works until its
access token expires (≤8 h after login), and then only the first one to refresh
survives. Logging in on the base also burns the base's login.

**Decision: option 3.** Use `CLAUDE_CODE_OAUTH_TOKEN` (setup-token) by default.
`clicker new --remote` (or `clicker remote <task>`) runs `claude auth login` in
that task's Sprite and then restarts the agent with `--remote-control`. Never bake
`~/.claude/.credentials.json` into the base.

Cleanup: removed the stale credentials from `spike`. Checkpoint `base-v1`
still holds a dead refresh token plus an access token that expires about 8 h after
login.

## Phase 1 end-to-end (2026-12-16)

`clicker new` with the 1Password service account (`op://clicker/claude/token`):
- `new` took 9.5 s (create, bootstrap and `initial` checkpoint). `new --base <task>:initial` took 9.8 s.
- Keep-awake: the initial `--prompt` fires `UserPromptSubmit`, so the busy marker and
  lease held a detached Sprite awake for the whole 15.5 min run. After `Stop`, the lease
  was released and the Sprite suspended within ~30–45 s, both for the fork and for the
  long task.
- Auth: `claude auth status` → `authMethod: oauth_token` (the subscription
  setup-token). The "Claude API" banner label is cosmetic.
- Fork quirk: a fork keeps the source's `~/work/<repo>` clones. Harmless, but forking
  from a clean base checkpoint is preferable.
- Claude auto-updates inside the Sprite ("Update installed · Restart to update").

## Remote Control sleep and wake (2026-12-17)

- A task Sprite slept for over 14 h. Tapping an ntfy push on a phone opened the wake
  page, woke the Sprite and forwarded to the session, which came back by itself with
  its conversation intact.
- claude rejoined the same session: no new disconnect line, and `agent.sh` did not
  need to reconnect. So sleeping does not always archive a session. The archive seen
  on 2026-12-16 (code 4090) followed a sleep, but its exact cause is unknown.
- The `agent.sh` reconnect is proven only for a manual disconnect (~16 s, which
  created a new session), not for an archived one.
