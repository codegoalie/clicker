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
