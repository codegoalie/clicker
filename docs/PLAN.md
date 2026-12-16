# clicker — remote agent sessions on Fly.io Sprites

Run Claude Code (and other CLI agents) inside a disposable Fly.io Sprite per task,
interact with it like a local session, and keep this machine's compute and
environment untouched.

## Decisions

| Topic | Choice |
|---|---|
| CLI language | Go (single binary) |
| Claude auth | Subscription, via long-lived token from `claude setup-token` → `CLAUDE_CODE_OAUTH_TOKEN` |
| Sprite lifetime | One Sprite per task, created from a golden base |
| Access paths | Terminal attach (tmux over TTY exec) **and** Claude Code Remote Control (phone/web) |

## Architecture

```
laptop: clicker ──(Sprites API / sprite CLI, TTY exec)──▶ Sprite <task>
                                                          ├─ tmux session "agent"
                                                          │   └─ claude --dangerously-skip-permissions
                                                          │      (Remote Control enabled)
                                                          ├─ /work/<repo>   git clone
                                                          ├─ env: CLAUDE_CODE_OAUTH_TOKEN, GH_TOKEN
                                                          ├─ hooks: Stop/Notification → push notify
                                                          └─ checkpoints = whole-VM undo
```

- **Attach:** `clicker attach <task>` = TTY exec of `tmux attach -t agent`. Detach
  leaves the agent running; reattach from anywhere.
- **Remote Control:** agent launched with Remote Control on, so the same session is
  reachable from claude.ai / the mobile app.
- **Freedom vs. blast radius:** permissions are skipped inside the Sprite. Containment
  comes from: initial checkpoint, fine-grained GitHub PAT scoped to the task's
  repos, subscription token only (no other local credentials), Sprite network
  egress policy.
- **Output:** agent pushes a branch / opens a PR. Dev servers via Sprite URL or proxy.
- **Config sync:** curated subset of `~/.claude` (CLAUDE.md, skills, settings,
  plugin list). Never credentials, `.env*`, or history.
- **Multi-harness:** an agent profile per tool (claude, codex, gemini, opencode):
  install cmd, auth env vars, launch cmd, config paths.

## CLI surface (target)

```
clicker new <task> --repo <url> [--agent claude] [--base <checkpoint>]
clicker attach <task>
clicker ls
clicker logs <task>
clicker checkpoint <task> [name] | restore <task> <checkpoint>
clicker stop <task> | rm <task>
clicker sync-config [<task>|--base]
clicker base build            # (re)build the golden base
```

## Code layout (proposed)

```
cmd/clicker/            main, cobra commands
internal/sprites/       client: create/destroy/exec(TTY)/checkpoint/policy
internal/agent/         profiles (claude, codex, …) + launch logic
internal/bootstrap/     embedded bootstrap.sh run inside the Sprite
internal/secrets/       resolve tokens from local keychain/env, inject as env
internal/configsync/    package curated ~/.claude subset into a tarball
```

Prefer the official Sprites Go SDK if it supports TTY exec and checkpoints;
otherwise shell out to the `sprite` CLI behind the `internal/sprites` interface.

## Phases

### 0. Spike (manual, no code)
Validate assumptions with the `sprite` CLI:
1. Claude Code preinstalled? Version?
2. `CLAUDE_CODE_OAUTH_TOKEN` from `claude setup-token` authenticates headlessly.
3. **Detached tmux survives**: does the Sprite hibernate and freeze the agent when
   nobody is attached? If yes → design keep-alive or wake-on-attach.
4. TTY attach: latency, resize, copy/paste, Ctrl keys.
5. Remote Control works from inside the Sprite (exact flag/command).
6. Checkpoint create/restore timing; can a new Sprite start from another's checkpoint?
7. Network policy: can we allowlist GitHub, Anthropic, package registries?

Findings go in `docs/spike.md`; adjust this plan.

### 1. MVP CLI
`new`, `attach`, `ls`, `rm` with embedded bootstrap (toolchains, git identity,
clone, secrets, tmux + agent launch) and an initial checkpoint.

### 2. Golden base
Prebuilt base with usual toolchains and synced config so `new` takes seconds.
`base build`, `sync-config`.

### 3. Multi-harness
Agent profiles + `--agent`.

### 4. Polish
Idle/question push notifications via hooks, `logs`, `checkpoint`/`restore`,
auto-hibernate/destroy policies for cost, egress policy defaults.

## Open risks
- Hibernation vs. long-running detached agents (spike item 3).
- Subscription token usage terms/limits for many concurrent sessions.
- Secret handling: tokens live in Sprite env; Sprites are destroyed per task.
