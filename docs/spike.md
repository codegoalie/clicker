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

## Open decision: Remote Control auth

Remote Control requires `claude auth login` (browser OAuth) instead of the
setup-token. Options:
1. Log in once on the golden base, and forks inherit `~/.claude/.credentials.json`.
   Risk: forks share one refresh token. If the token rotates, one session's refresh
   may sign out the others. Needs testing.
2. Run `claude auth login` per task, as an extra interactive step in `clicker new`.
3. Use terminal attach only with the setup-token; turn on Remote Control per task
   by logging in only when you want phone access.
