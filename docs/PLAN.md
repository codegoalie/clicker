# clicker — remote agent sessions on Fly.io Sprites 2

Run Claude Code (and other CLI agents) inside a disposable Sprites 2 Sprite per
task, interact with it like a local session, and keep this machine's compute and
environment untouched.

## Decisions

| Topic | Choice |
|---|---|
| Platform | **Sprites 2** (API version `2026-12-01`; the old `sprite` CLI does not work with it) |
| CLI language | Go, using `github.com/superfly/sprites-go` (>= v0.3.3) for control-plane calls |
| Claude auth | Subscription, via long-lived token from `claude setup-token` |
| Sprite lifetime | One Sprite per task, **forked from a golden base checkpoint** |
| Access paths | Terminal attach (SSH → tmux) by default. Remote Control is opt-in per task (`--remote`) and needs a per-task `claude auth login`, because refresh tokens rotate and can't be shared across forks (see spike.md) |

## Sprites 2 facts that shape the design

- **SSH control plane:** `ssh <org>@sprites.dev sprite <cmd>` and an interactive
  shell at `ssh <sprite>--default--<org>@sprites.dev`. SSH key is bound to the org
  via a one-time browser code. → attach is plain SSH; no custom TTY client needed.
- **Detached exec dies after 30 s** without reattach. → the agent must not be a
  bare exec child; run it under a **Sprite service** (`sprite-env service register`)
  that owns a tmux session.
- **Sprites sleep when unused**; suspended processes resume on wake but do no work
  while asleep. → a task Sprite runs **always-on** (auto-sleep off) while the
  agent works, and re-enables auto-sleep when the agent goes idle (Stop hook).
  Keep-awake leases (≤1 h, renewable) are the fallback.
- **Checkpoints capture disk + services, not memory; forks copy disk** (fork depth
  ≤8, many forks per checkpoint). → golden base = a checkpoint; each task = a fork.
- **Custom images** (`sprite create <name> <image:tag>`, linux/amd64, pinned tag)
  are an alternative base if checkpoints prove awkward.
- **Strict egress policy** per Sprite (adding first rules cold-restarts it);
  forks inherit the policy at fork time.
- **Connectors** keep credentials in the Sprites gateway so the Sprite never holds
  the token. Check whether they cover GitHub/Anthropic; otherwise inject env.
- **Scoped tokens** with TTL for clicker's own API access.
- Limits: iad region only, default 10 running Sprites / 10 creates per minute,
  default size 8 CPU / 8 GB / 100 GB. Billing is per second while awake.

## Architecture

```
laptop: clicker ──(sprites-go API)──▶ fork base checkpoint → Sprite <task>
        clicker attach ──ssh──────▶  <task>--default--<org>@sprites.dev → tmux attach
                                     Sprite <task>
                                     ├─ service "agent": tmux session running
                                     │   claude --dangerously-skip-permissions
                                     │   (Remote Control enabled)
                                     ├─ /work/<repo>   git clone
                                     ├─ creds: connectors, else env (CLAUDE_CODE_OAUTH_TOKEN, GH_TOKEN)
                                     ├─ hooks: Stop/Notification → push notify + allow sleep
                                     ├─ egress policy: GitHub, Anthropic, package registries
                                     └─ checkpoints = whole-VM undo
```

- **Freedom vs. blast radius:** permissions are skipped inside the Sprite.
  Containment: per-task fork, initial checkpoint, fine-grained GitHub PAT scoped to
  the task's repos, subscription token only, strict egress policy.
- **Output:** agent pushes a branch / opens a PR. Dev servers via per-service URLs.
- **Config sync:** curated subset of `~/.claude` (CLAUDE.md, skills, settings,
  plugin list) baked into the base. Never credentials, `.env*`, or history.
- **Multi-harness:** an agent profile per tool (claude, codex, gemini, opencode):
  install cmd, auth, launch cmd, config paths.

## CLI surface (target)

```
clicker new <task> --repo <url> [--agent claude] [--base <checkpoint>] [--remote]
clicker remote <task>          # claude auth login in the task Sprite, restart with --remote-control (done)
clicker attach <task>          # ssh + tmux attach
clicker ls
clicker logs <task> [-n N] [--service]   # agent screen history, or service log
clicker checkpoint <task> [name] | checkpoints <task> | restore <task> <checkpoint>
clicker stop <task> | rm <task>
clicker base build | base sync-config
```

## Code layout (proposed)

```
cmd/clicker/            main, cobra commands
internal/sprites/       wrapper over sprites-go: fork/create/delete/exec/service/checkpoint/policy
internal/agent/         profiles (claude, codex, …) + service definition
internal/bootstrap/     embedded scripts run inside the Sprite
internal/secrets/       resolve tokens locally, deliver via connector or env
internal/configsync/    curated ~/.claude subset → tarball
```

## Phases

### 0. Spike (manual, via SSH; no code)
1. Org on Sprites 2; SSH key bound; `sprite create spike` works.
2. Is Claude Code in the base image? If not, install and note time.
3. `claude setup-token` token authenticates headlessly in the Sprite.
4. Agent in tmux under a **service** survives SSH disconnect.
5. Always-on toggle and auto-sleep re-enable: exact command/API.
6. SSH attach: latency, resize, copy/paste, Ctrl keys.
7. Remote Control works from inside the Sprite (exact flag/command).
8. Checkpoint → fork timing; does a fork keep the service definition?
9. Egress policy allowlist for GitHub, Anthropic, npm/PyPI/Go proxy.
10. Connectors: can they supply GitHub and Claude credentials?

Findings go in `docs/spike.md`; adjust this plan.

### 1. MVP CLI
`new` (fork base → clone → start agent service → checkpoint), `attach`, `ls`, `rm`.

### 2. Golden base
`base build` (toolchains, agents, synced config, egress policy → checkpoint) and
`base sync-config`.

### 3. Multi-harness
Agent profiles + `--agent`.

### 4. Polish
Push notifications via ntfy (done), Remote Control per task (done) with keep-awake grace period, keyed public wake link and startup-dialog dismissal (done), auto-sleep handoff, `logs`, `checkpoint`/`checkpoints`/
`restore` (secrets and identity preserved across a restore) and the max-awake guard (done), spend limits, cleanup of finished tasks.

## Open risks
- Always-on cost if an agent stalls without firing Stop: mitigated by the max-awake guard (stall 120 min / turn 720 min defaults, see setup.md); a stuck agent still bills until a limit is hit.
- Subscription token limits across concurrent sessions.
- iad-only region, no SOC 2 / EU DPA yet.
- Some sprites-go methods return 409 on Sprites 2 (file ops); use exec instead.
