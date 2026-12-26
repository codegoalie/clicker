# clicker

Run Claude Code in a disposable cloud VM per task, and use it like a local session.

`clicker new` creates a [Fly.io Sprite](https://sprites.dev), clones your repo into
it and starts Claude Code in tmux. You can attach over SSH, detach and close your
laptop. The agent keeps working, and the Sprite goes to sleep when the agent is done.

```sh
# from a checkout of a GitHub repo, or pass --repo <url>
clicker new fix-login --prompt "Fix the login redirect bug"
clicker attach fix-login     # detach with Ctrl-b d
clicker rm fix-login
```

## Requirements

- Go 1.27.5 or later, to build
- `ssh`, with a key bound to a Sprites 2 org
- The [1Password CLI](https://developer.1password.com/docs/cli/) (`op`), which clicker uses to read secrets
- A Claude subscription token from `claude setup-token`, stored in 1Password

## Install

From a checkout of this repo:

```sh
go build -o clicker ./cmd/clicker
```

Then put the `clicker` binary on your `PATH`.

### Shell completion

Tab completes commands, flags and task names. For zsh, add this to `~/.zshrc`
after `compinit` (or after oh-my-zsh is sourced, if you use it):

```sh
source <(clicker completion zsh)
```

For other shells, see `clicker completion --help`. Task names are fetched live
over `ssh`, so Tab takes a moment.

## Setup

1. Save the Claude token in 1Password at `op://clicker/claude/token`,
   or set `CLICKER_CLAUDE_TOKEN_REF` to another reference.
2. Set `CLICKER_ORG` to the name of your Sprites org.
3. Store a fine-grained GitHub token in 1Password and set `CLICKER_GH_TOKEN_REF`
   to its reference. It logs in `gh` in each task and lets git clone and push
   private repos over `https://` URLs. Without it, `gh` is unauthenticated.
4. Optional: run `clicker base build`. It creates a base Sprite with extra tools
   (pnpm, ripgrep, ast-grep) and parts of your `~/.claude` config: `CLAUDE.md`, the
   status line, selected settings and plugins. The Sprites plugin is disabled in
   tasks. New tasks fork from its latest checkpoint.

If a repo has a `.clicker/setup.sh`, `clicker new` runs it before starting Claude,
for example to install tools. See [Per-repo setup](docs/setup.md#per-repo-setup).

[docs/setup.md](docs/setup.md) covers unattended 1Password access, phone
notifications through ntfy and running clicker from Termux on Android.

## Commands

| Command | What it does |
|---|---|
| `clicker new <task>` | Create a Sprite and start the agent. Takes `--repo <url>` (default: the current directory's GitHub origin), `--prompt`, `--remote`, `--base <sprite>:<checkpoint>` and `--no-base` |
| `clicker attach <task>` | Attach to the agent's tmux session, starting it if needed |
| `clicker ls` | List tasks and their status |
| `clicker logs <task>` | Show recent screen history, or the service log with `--service` |
| `clicker remote <task>` | Continue the session from the Claude app or claude.ai/code. `--off` disables it |
| `clicker checkpoint <task> [name]` | Save the Sprite's disk, including the conversation |
| `clicker checkpoints <task>` | List a task's checkpoints |
| `clicker restore <task> <checkpoint>` | Roll files and the conversation back to a checkpoint |
| `clicker notify test <task>` | Send a test push notification |
| `clicker rm <task>` | Delete the Sprite |
| `clicker base build`, `sync`, `ls` | Build the base, sync your Claude config to it, or list its versions |

Task names use lowercase letters, digits and dashes. Run `clicker <command> --help`
for all flags.

## Configuration

Set these in your local environment:

| Variable | Default | Purpose |
|---|---|---|
| `CLICKER_ORG` | required | Sprites org (or use `--org`) |
| `CLICKER_CLAUDE_TOKEN_REF` | `op://clicker/claude/token` | Claude token |
| `CLICKER_GH_TOKEN_REF` | unset | GitHub token; also authenticates `gh` in tasks |
| `CLICKER_NTFY_REF` | `op://clicker/ntfy/url` | ntfy topic URL. Notifications are off if the default can't be read |
| `CLICKER_NTFY_TOKEN_REF` | unset | ntfy access token |
| `CLICKER_OP_TOKEN_FILE` | `~/.config/clicker/op-service-account-token` | 1Password service account token file |

## Security and cost

- Claude runs with `--dangerously-skip-permissions`. The Sprite isolates it from your
  machine, but it can use any credential you give it, and clicker does not restrict its
  network access. Scope the GitHub token to the repos you need.
- The Claude, GitHub and ntfy credentials are stored in a file inside each task's
  Sprite, and therefore in its checkpoints. The base Sprite holds none of them.
- Sprites bill while awake. If the agent stalls for 2 hours or a single turn runs for
  12, clicker stops keeping the Sprite awake. [docs/setup.md](docs/setup.md#max-awake-guard)
  explains how to change these limits.

## Development

```sh
go test ./...
```

The CLI runs `ssh` for everything it does on Sprites. The scripts that run inside a
Sprite are in `internal/bootstrap` and are embedded in the binary.

- [docs/setup.md](docs/setup.md): setup, Remote Control, restore behavior and limits
- [docs/PLAN.md](docs/PLAN.md): design decisions and roadmap
- [docs/spike.md](docs/spike.md): what we learned about Sprites 2

## License

[MIT](LICENSE)
