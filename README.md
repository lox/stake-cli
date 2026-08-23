# stake-cli

`stake-cli` is a command-line client for working with [Stake](https://hellostake.com) session-token-backed accounts.

## Features

- XDG-backed local auth store
- Direct CLI access to Stake using stored session tokens
- Browser-first login with optional 1Password-backed credential and MFA entry
- Current ASX and US cash balances
- Normalized ASX and US trades from Stake

## Library Usage

The direct Stake client and stored-session package are publicly importable for other tools and libraries:

```go
import "github.com/lox/stake-cli/pkg/stake"
import "github.com/lox/stake-cli/pkg/sessionstore"
```

## Auth Setup

Preferred browser-first login:

```bash
./dist/stake-cli auth login
./dist/stake-cli auth login primary
./dist/stake-cli auth login example-trust
```

That flow runs headless by default and uses configured 1Password credentials to complete login and MFA. Pass `--headless=false` to open a visible browser for manual authentication.

Without `--alias`, `--user-id`, or a positional alias, `auth login` starts in discovery mode. It captures the first available session, infers the active alias, then writes all linked aliases it can discover.

If the alias is new, the CLI waits for you to press Enter in the terminal before capturing `localStorage.sessionKey`.

If the alias already exists in the auth store and has a known `user_id`, `auth login` watches for `sessionKey` automatically and aligns the captured browser session to that stored account before saving the token.

To target the initial login explicitly, use either `--alias` or `--user-id`:

```bash
./dist/stake-cli auth login --alias primary
./dist/stake-cli auth login --user-id 11111111-2222-3333-4444-555555555555
```

After the first successful capture, `auth login` discovers the linked Stake users, generates deterministic aliases such as `personal`, trust slugs like `example-trust`, and `smsf`, then runs additional isolated browser logins for the remaining aliases so each saved account gets its own fresh token. This avoids `/api/user/switch` invalidating tokens that were already written earlier in the sync.

When 1Password automation is configured, those follow-up alias captures reuse the same stored credentials automatically. Without 1Password automation, each additional alias capture still runs in its own browser session and may require you to complete the login flow again.

You can also have `auth login` load credentials from 1Password and submit the Stake login form for you.

Service-account auth:

```bash
export OP_SERVICE_ACCOUNT_TOKEN="ops_..."

./dist/stake-cli auth login primary \
  --op-item op://Private/stake.com
```

Desktop-app auth:

```bash
./dist/stake-cli auth login example-trust \
  --op-item op://Private/stake.com \
  --op-account my.1password.com
```

After a successful login, `stake-cli` stores the resolved `op-item` and `op-account` alongside that account's saved metadata, so later runs can usually use a bare command such as `./dist/stake-cli auth login example-trust`.

The 1Password-backed flow expects the item to expose Stake credentials through standard fields:

- `username` for the email address
- `password` for the password
- a TOTP field for MFA when the account requires one

The CLI first tries the common built-in TOTP field names, then falls back to scanning the item metadata so custom sections and generated OTP field IDs still work.

The 1Password SDK reports the built-in Private vault as `Personal`. `stake-cli` accepts either vault name when resolving `op://vault/item`, so `op://Private/...` and `op://Personal/...` both work for the default personal vault.

When 1Password automation is enabled, `stake-cli` fills the email and password fields, submits the Angular Material login UI, and enters MFA automatically if Stake prompts for it. If Stake briefly returns to `/auth/login` while the session is still settling, the CLI retries the automated sign-in and keeps waiting for a usable browser session token before saving anything.

Stored auth defaults to:

```text
${XDG_CONFIG_HOME:-~/.config}/stake-cli/accounts.json
```

Fallback manual token capture:

1. Log in to [Stake](https://hellostake.com) in your browser.
2. Select the account you want to use.
3. Open browser DevTools and go to the Network tab.
4. Filter requests by `Fetch/XHR` and search for `/api/user`.
5. Open one of those requests and copy the `stake-session-token` request header value.

Treat that token like a password.

Add one or more Stake accounts with a local name and session token:

```bash
./dist/stake-cli auth add primary --token "your-session-token"
./dist/stake-cli auth add secondary --token "your-session-token"
```

The CLI validates the token against `/api/user`, stores the discovered account metadata, and will persist any fresher `Stake-Session-Token` value that later responses return.

Useful auth commands:

```bash
./dist/stake-cli auth list
./dist/stake-cli auth token primary
./dist/stake-cli auth token primary --json
./dist/stake-cli auth probe primary --interval 30s
./dist/stake-cli auth remove primary
```

`auth token` prints the raw session token by default for shell use. Add `--json` to include stored metadata such as `user_id`, `email`, `account_type`, and `updated_at` alongside the token.

`auth probe` keeps validating one stored session until it fails, you interrupt it, or `--max-attempts` is reached. Each probe result is logged to stderr, and the final JSON summary on stdout records how long the token survived, whether Stake rotated it, and the last validation error.

## Direct CLI

Once auth is stored locally, `stake-cli` talks directly to Stake:

```bash
./dist/stake-cli status
./dist/stake-cli users primary
./dist/stake-cli cash primary
./dist/stake-cli trades primary
```

For testing, you can point the CLI at a different API base URL:

```bash
./dist/stake-cli --base-url http://127.0.0.1:18081 status
```
