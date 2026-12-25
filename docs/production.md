# Run a generated app in production

What to set before real users arrive. It applies to the Go and Rust APIs, alone
or inside a fullstack, mobile, or workspace project, from registry `v0.12.0`.
From registry `v0.18.0`, every generated project has a root `DEPLOYMENT.md`,
"Before you go live": a checklist filled from its stack and features, with a
section per app in a workspace. The proxy and limits detail is in each API's
`docs/API.md`.

Two settings matter more than the rest, because getting them wrong stays
invisible until the day it hurts:

1. [`TRUSTED_PROXIES`](#1-behind-a-load-balancer-set-trusted_proxies), behind any
   load balancer or proxy.
2. [The backup encryption key](#2-save-the-backup-encryption-key), when you host
   PostgreSQL yourself.

## 1. Behind a load balancer: set `TRUSTED_PROXIES`

> **If a load balancer, proxy, or web server sits in front of the API and
> `TRUSTED_PROXIES` is empty, every signed-out visitor shares one rate limit.**
> One busy visitor, or one attacker, can block sign-in for everyone.

The API sees the proxy's address instead of the visitor's. It only believes the
visitor address a proxy passes on when you say the proxy can be trusted. When it
detects the problem it logs, once:

```text
requests arrive through a proxy but TRUSTED_PROXIES is not set
```

Set it to the IPs or CIDR ranges the **proxy connects from**:

| In front of the API | `TRUSTED_PROXIES` |
| --- | --- |
| nginx or Caddy on the same machine | `127.0.0.1,::1` |
| A proxy or web app in the same Docker network | The network's subnet: `docker network inspect <network>` |
| AWS ALB | The CIDR ranges of the load balancer's subnets |
| Cloudflare, then your proxy | Your proxy's address **and** Cloudflare's published ranges |

- List every hop between the visitor and the API.
- Never use `0.0.0.0/0` or `::/0`: anyone could then claim any address and avoid
  the limits.
- Make the API reachable only through the proxy.
- **Fullstack apps:** the Next.js server is a hop too. It passes the visitor's
  address to the API, so include the web server's address, and put a proxy in
  front of the web server.

Check from two different networks. Each should count down from its own full
allowance:

```bash
curl -s -o /dev/null -D - https://api.example.com/api/v1/ping | grep -i ratelimit-remaining
```

## 2. Save the backup encryption key

> **If you lose `WALG_LIBSODIUM_KEY`, every backup is permanently unreadable.**
> Nobody can recover it, including the storage provider.

`backup:wal-g` adds a self-hosted PostgreSQL that archives every change to
S3-compatible storage, encrypted, and can be restored to any minute of about the
last seven days:

```bash
smokeforge add backup:wal-g --project-dir my-api
```

Before the first real data goes in:

1. Create the key: `openssl rand -hex 32`.
2. Save it in **two places off the server**, such as the team password manager and
   a sealed copy with the business owner, with the storage address and access keys.
3. Give at least two people access.
4. Restore once on another machine using only what you saved.

To change the key, also set a new, empty `WALG_S3_PREFIX`: a new key cannot read
old backups. Keep the old key as long as you may need the old backups.

The generated runbook, `docs/runbooks/postgres-backup-and-restore.md`, has the
exact restore commands. The registry's CI runs them as written: it drops a table
and brings every row back.

`compose.db.yaml`, from the plain `database` feature, is for development and has
no backups. A managed database needs its own automatic backups turned on.

## 3. Share limits between instances

Rate limits are counted per process. With more than one API instance, add
`cache:redis` so they share one count. If Redis fails, requests are allowed and a
warning is logged.

Idempotency keys need nothing extra. They live in PostgreSQL with the change they
protect, so they hold across instances with or without Redis.

## 4. Order the timeouts

Each layer must give up before the one around it, or visitors get a dropped
connection instead of a clear error:

```text
proxy > WRITE_TIMEOUT > LONG_REQUEST_TIMEOUT >= REQUEST_TIMEOUT
DATABASE_STATEMENT_TIMEOUT >= LONG_REQUEST_TIMEOUT
```

The API refuses to start when its own values are out of order. Rust uses the same
names with a `_SECONDS` suffix, and has no `WRITE_TIMEOUT`.

## 5. Tighten unknown fields

`JSON_UNKNOWN_FIELDS=log` accepts fields the API does not declare and logs a
warning. When the warnings stop, set it to `reject`.

## What every generated API guarantees

Go and Rust answer alike, and the registry's CI compares running servers:

- Errors are `application/problem+json` with a stable `code`.
- Oversized bodies are `413`, timeouts `504`, and rate limits `429` with
  `Retry-After` and `RateLimit-*`.
- A request repeated with the same `Idempotency-Key` runs once. A duplicate of a
  running request gets `409 idempotency_in_progress`; retry it after
  `Retry-After`.
- Any number of instances may run migrations at once.

The full table is in each API's `docs/API.md`.

## Keep the record current

Every generated project has a `FEATURES.md` (what exists and what is planned) and
a `CHANGELOG.md`. Its agent instructions tell coding agents to update both in the
same change as the code.
