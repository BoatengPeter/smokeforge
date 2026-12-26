# smokeforge stack catalog

The stacks, versions, and defaults smokeforge targets. Next.js and the Go/Gin
backend, the Rust/Axum backend, the Electron desktop base, the native egui
desktop base, the Android Compose and iOS SwiftUI bases, and the composable
workspace root are implemented; Python and GPUI remain provisional.
Items marked **deferred** are not yet shipped and require the decisions noted.

## Status legend

| Status | Meaning |
| --- | --- |
| Implemented | Generated and validated end-to-end |
| In progress | Actively being built in the registry |
| Provisional | Language/platform chosen; package-level choices pending |
| Deferred | Explicitly out of the current milestone |

## CLI and tooling

| Component | Version | Notes |
| --- | --- | --- |
| Go | 1.26.12+ | Security-patched toolchain |
| Cobra | 1.10.2 | Command tree |
| huh | 1.0.0 | Interactive wizard |
| lipgloss | 1.1.0 | Terminal styling |
| yaml.v3 | 3.0.1 | Manifest/overlay parsing |
| go-toml/v2 | 2.4.3 | TOML patches |
| x/mod | 0.43.0 | `go.mod` dependency edits |
| Lint | golangci-lint v2.11.0 | 48 linters including gosec |
| Security | govulncheck | CI on every push/PR |
| Release | goreleaser v2 | Linux/macOS/Windows amd64/arm64 |

CLI tests: Go unit/integration/race, generated fixture build, cross-build matrix.

## Frontend — Next.js

**Status:** base and core overlays implemented; standalone, fullstack auth, Docker, CI, and analytics wired.

| Component | Version | Notes |
| --- | --- | --- |
| Next.js | 16.4.6 | App Router, Turbopack |
| React | 19.3.0 | Matches official `create-next-app` |
| TypeScript | 5.9.3 | Pinned; TS 7 upgrade after registry CI |
| Node.js | 24 LTS | `.nvmrc` 24 |
| Package managers | pnpm 11.13.1 default; npm 11.18.0; bun 1.3.14 | Chosen via `package_manager` |
| Tailwind CSS | 4.3.3 | `@tailwindcss/turbopack` 4.3.3 |
| UI system | shadcn/ui (CLI-generated) | Lucide icons; ESLint rejects native controls and `native-select` |
| Dates | `Intl`, one shared formatter | `NEXT_PUBLIC_APP_LOCALE` (`en-US`) and `NEXT_PUBLIC_APP_TIME_ZONE` (`UTC`), fixed at build time |
| Motion | 14.13.0 | Scroll reveals, reduced-motion support, interaction feedback |
| Logging | Pino 10.4.0 | Server-side log baseline (see Defaults) |
| Telemetry | OpenTelemetry JS API 1.10.0, SDK 3.2.0, OTLP/HTTP exporters 0.303.0 | API in the base; SDK and OTLP/HTTP export with `observability` |
| ESLint | 9.39.5 | Flat config + `eslint-config-next` 16.4.6 |
| Jest | 30.5.2 | `next/jest`, jsdom |
| Testing Library | React 16.3.3; jest-dom 7.0.1 | Component tests |
| Playwright | 1.65.0 | E2E overlay |
| React Hook Form | 7.92.0 | Auth/forms overlay; `@hookform/resolvers` 7.0.6 |
| Zustand | 5.1.0 | Client UI state; per-request provider for SSR safety |
| TanStack Query | 5.107.1 | Server-state cache, query keys, and mutation hooks |
| Zod | 4.6.7 | API and form validation |
| Postgres | 17 | Optional database overlay |
| Drizzle ORM | 0.45.4 | `drizzle-kit` 0.31.11 |
| Better Auth | 1.7.22 | Email/password + email OTP sessions |
| PostHog JS | 1.447.15 | Optional privacy-first overlay |
| Deployment | Node/Docker | `output: "standalone"` |
| Search visibility | `search_visibility`: `auto` (default), `public`, `private` | `auto` is public standalone, private in a workspace; private sends `X-Robots-Tag: noindex, nofollow`, noindex metadata, no sitemap; `SEARCH_NOINDEX=true` for a public staging build |

### Defaults

- Master preset is `fullstack`: `database:postgres`, `auth:session`, `state:zustand`, `data:tanstack-query`.
- `frontend` is the base-only preset; add E2E, Docker, CI, and PostHog with feature flags.
- Required companions are auto-added; removal of a required feature is blocked
  unless `--cascade` is explicit.
- One composable `next` base; standalone = base only, fullstack = base + overlays.
- Backend is standard `src/app/api/**/route.ts` Route Handlers.
  - `/api/health`, `/api/auth/[...all]`, versioned resources under `/api/v1`.
  - Success `{ "data": ... }`; errors `{ "error": { "code", "message", "fields" } }`.
- App Router with `src/`, `@/*` alias, Server Components by default.
- Metadata API, generated OpenGraph image, sitemap, robots.
- Tailwind v4 CSS-first tokens; no `tailwind.config.ts`.
- Forms: React Hook Form + Zod with auth. State: Zustand provider with the state
  overlay; TanStack Query owns server state; no module-level request state.
- Jest for unit tests; Playwright for e2e with the testing overlay.
- PostHog: client-only, opt-in, autocapture off, no session recording.
- Log baseline (shared with Go and Rust): Pino writes one JSON object per line
  on stdout with `time`, `level`, `msg`, `service`, `env`, and `version`
  (readable lines when `APP_ENV=development`). `src/proxy.ts` keeps a valid
  `X-Request-ID` (at most 128 characters of `[A-Za-z0-9._-]`) or replaces it
  with a UUIDv7; lines logged inside `withApi` carry `request_id`. An invalid
  `LOG_LEVEL` or `APP_ENV` stops startup; `server started` and
  `server stopped` lines bracket the process. `withApi(route, handler)` writes
  one `http request` line per Route Handler request (page renders are not
  logged) with the declared route pattern in the shared `{name}` form (a test
  keeps it in step with the folder), status-based level, `duration_ms`,
  and `client.address` (`TRUSTED_PROXIES`, from the socket peer recorded via
  Node's `http.server.request.start` channel); `LOG_REQUESTS=false` turns it
  off. Redaction is deep and case-insensitive (replacing Pino's top-level
  `redact`), and unexpected errors are logged as `panic recovered` with their
  stack.
- Lockfiles are created by the first install (pnpm-lock.yaml, package-lock.json,
  or bun.lock). Exact dependency pins ship in `package.json`.

### Project-scoped skills

Generated Next apps receive these under `.agents/skills` and `.claude/skills`,
plus `AGENTS.md`, `CLAUDE.md`, and `skills-lock.json`:

- `nextjs-app-router-patterns`
- `better-auth-best-practices`
- `better-auth-security-best-practices`
- `github-actions-templates`
- `zustand`
- `vercel-react-best-practices`
- `vercel-composition-patterns`
- `frontend-design`
- `web-design-guidelines`
- `tailwind-design-system`
- `zod`
- `robots-txt`

They are scoped to the generated frontend app, not the smokeforge CLI repo.

### Planned overlays

| Overlay | Status | Notes |
| --- | --- | --- |
| `database:postgres` | Implemented | Drizzle schema, migrations, compose override |
| `state:zustand` | Implemented | Store, actions, provider, selectors, tests |
| `data:tanstack-query` | Implemented | QueryClient provider, typed query/mutation/auth hooks |
| `testing:e2e` | Implemented | Playwright config, smoke test, Makefile targets |
| `auth:session` | Implemented | Better Auth email/password, OTP verification/reset |
| `auth:bff` | Implemented | Next.js BFF for Go/Rust API JWT; HttpOnly cookies, refresh rotation |
| `totp` | Deferred | Better Auth TOTP plugin later |
| `analytics:posthog` | Implemented | Client-only, consent-first |
| `docker` | Implemented | Non-root multi-stage, package-manager aware |
| `ci:github` | Implemented | GitHub Actions; E2E steps run only when Playwright exists |
| `cache:redis` | Deferred | Go cache overlay exists; Next.js cache is not planned |
| `queue` | Deferred | Go RabbitMQ overlay exists; Next.js queue is not planned |

## Fullstack — Next.js + API

**Status:** implemented for Go/Gin and Rust/Axum APIs.

| Piece | Location | Responsibility |
| --- | --- | --- |
| API | `apps/api` | JWT issuance, refresh rotation, database, business rules |
| Web | `apps/web` | App Router UI, BFF, TanStack Query |
| Workspace | root | `CONTEXT-MAP.md`, Makefile, root compose, GitHub Actions |
| BFF | `apps/web/src/app/api/auth/*` | Same-origin auth routes; HttpOnly cookies |
| Hooks | `apps/web/src/lib/query/hooks.ts` | `useAuthSession`, `useLogin`, `useRegister`, `useLogout` |

Fullstack presets: `fullstack-api` = API + explicit Next.js + Postgres/JWT +
TanStack Query + Docker + CI; `mobile-api` = API + one or both mobile clients,
Postgres/JWT, and CI. `smokeforge new` accepts `--backend`, explicit
`--frontend next`, repeatable `--mobile`, and optional `--desktop electron`.
API + mobile without web uses `workspace/mobile`.

With `--desktop electron` and explicit `--frontend next`, the workspace also
gets `apps/desktop`: the React Router app shell, Drizzle-backed SQLite, TanStack Query, Zustand, main-process
API auth, safeStorage refresh tokens, and a root desktop CI job. Optional
`shell:tray` and `auth:oauth-pkce` features are available. Offline Library sync
is included with idempotency, version checks, retries, and manual conflicts.

Root compose extends the generated API/web compose files, adds Postgres and the
migration service for the fullstack preset, and wires `API_URL=http://api:8080`.
Root CI detects Go or Rust and runs API checks plus conditional web, Android,
and iOS jobs. Root `CONTEXT-MAP.md` points at the API, web, and mobile
`CONTEXT.md` files.

## Backend — Go/Gin

**Status:** implemented; all four architecture bases and the PostgreSQL, JWT,
TOTP, Redis cache, RabbitMQ queue/scheduler, leader election, dedupe,
compression, image media, Meilisearch search, queue-backed search sync, signed
pagination, Docker, and CI overlays are wired.

| Component | Version | Notes |
| --- | --- | --- |
| Go | 1.26.12 | Same toolchain baseline as the CLI |
| Gin | 1.12.0 | HTTP router and middleware |
| OpenAPI | `oapi-codegen` 2.5.0 | Spec-first generated Gin server interfaces |
| Swagger UI | `swaggest/swgui` 1.8.9 | Embedded UI served at `/docs` |
| Validation | `go-playground/validator` 10.30.6 | Request boundary validation |
| Config | `caarlos0/env` 11.4.2 | Typed env config; local `godotenv` |
| Logging | Zap 1.28.0 | Log baseline (see Defaults) |
| Telemetry | OpenTelemetry Go 1.48.0, contrib `instrumentation/runtime` 0.73.0 | API in every base; SDK and OTLP/HTTP export with `observability` |
| Rate limiting | Built in, no dependency | GCRA per identity or address and per policy; bounded in memory, or shared with `cache:redis` |
| UUID | `google/uuid` 1.6.0 | UUIDv7 identifiers |
| Postgres | 17 | Optional database overlay |
| pgx | 5.13.0 | Connection pool and SQL driver |
| sqlc | 1.31.1 | Compile-checked queries |
| goose | 3.30.1 | Embedded migrations |
| AWS SDK | v1.47.3 | S3-compatible media storage and presigning |
| MinIO | latest | Optional private media bucket |
| imgproxy | 3.30.1 | Optional signed image transformations |
| nginx | 1.28.2 | Optional transform response cache |
| Meilisearch | 1.6 | Optional public full-text search |
| Redis | 8 | Optional cache, dedupe markers, scheduler lease |
| RabbitMQ | 4.1 | Optional durable queue, retries, and DLQ |
| JWT | `golang-jwt/jwt/v5` 5.3.1 | HS256 access and MFA tokens |
| Passwords | `x/crypto` 0.59.0 | Argon2id |
| TOTP | `pquerna/otp` 1.5.0 | Enrollment, verification, recovery codes |
| Dev reload | Air 1.67.4 | `make dev` |
| Lint/security | golangci-lint 2.11.0, govulncheck | `make ci` and `make vulncheck` |
| Deployment | Docker | Multi-stage, non-root Alpine runtime |

### Architecture choices

Choose one stack ID at generation time:

| Stack ID | Use it for |
| --- | --- |
| `go/gin-flat` | Small services and prototypes; one application package |
| `go/gin-layered` | General-purpose API; transport → app → service seams |
| `go/gin-hexagonal` | Boundary-heavy services; domain, ports, adapters |
| `go/gin-ddd` | Complex domains; bounded context with domain/application layers |

All four share the same scaffold contract: `cmd/api`, `internal/httpapi`,
configuration anchors, feature-owned packages, and one overlay family.

### Defaults

- Presets: `api` (default; Postgres + JWT) and `api-custom` (select database,
  cache, queue, scheduler, dedupe, compression, auth, TOTP, media, search,
  search sync, pagination, Docker, and CI).
- Base API: `/healthz`, `/readyz`, `/api/v1/ping`, Swagger UI, merged OpenAPI,
  RFC 9457 errors, request IDs, recovery, body limits, CORS, rate limiting, and
  graceful shutdown.
- Log baseline (shared with Rust and Next.js): Zap writes one JSON object per
  line on stdout with `time`, `level`, `msg`, `service`, `env`, and `version`
  (console when `APP_ENV=development`). A valid incoming `X-Request-ID` (at
  most 128 characters of `[A-Za-z0-9._-]`) is kept, anything else becomes a
  UUIDv7, and every log line of the request carries `request_id`. An invalid
  `LOG_LEVEL` fails startup; `server started` and `server stopped` lines
  bracket the process. One `http request` line per request carries the route
  pattern in the shared `{name}` form (`/items/:id` logs as `/items/{id}`;
  never the raw path), status-based level, `duration_ms`, and
  `client.address` (`TRUSTED_PROXIES`); successful probes are skipped and
  `LOG_REQUESTS=false` turns it off. A redacting Zap core drops credential
  headers and censors secret keys at any depth; panics are logged with their
  stack, route, and request ID.
- Database: explicit goose migrations through `cmd/migrate`; the API never
  migrates on startup.
- Auth: email/password, HS256 access tokens, rotating hashed refresh sessions,
  Google OAuth via Gothic, email verification/reset, and optional TOTP.
- Database workflow: goose migrations embedded in a migrator binary, `sqlc.yaml`
  at the project root, and an opt-in deterministic seed command.
- Skills: all 17 Go skills plus `sql-optimization-patterns` and
  `postgresql-optimization` are installed under `.agents/skills` and
  `.claude/skills`, with `skills-lock.json`, `AGENTS.md`, `CLAUDE.md`, and
  `CONTEXT.md`.

### Project-scoped Go skills

Every generated Go app receives:

- `golang-code-style`, `golang-testing`, `golang-error-handling`,
  `golang-security`, `golang-safety`, `golang-context`, `golang-naming`,
  `golang-documentation`, `golang-design-patterns`,
  `golang-structs-interfaces`, `golang-performance`, `golang-concurrency`,
  `golang-lint`, `golang-benchmark`, `golang-troubleshooting`,
  `golang-spf13-viper`, and `golang-swagger`.

### Overlays

| Overlay | Status | Notes |
| --- | --- | --- |
| `database:postgres` | Implemented | pgx pool, statement and lock timeouts, goose migrator safe for several replicas, readiness |
| `auth:jwt` | Implemented | Users, HS256, rotating refresh, Google OAuth, SMTP/local email |
| `totp` | Implemented | Enrollment, recovery codes, second-factor login |
| `docker` | Implemented | Multi-stage, non-root, health check |
| `ci:github` | Implemented | Format, vet, lint, tests, race, build, govulncheck |
| `cache:redis` | Implemented | Fail-open cache, TTLs, rate limits shared between instances |
| `backup:wal-g` | Implemented | Encrypted point-in-time PostgreSQL backups for Debian or Ubuntu (glibc) images, a tested restore runbook, and `postgres_exporter` 0.21.1 with WAL archive alerts and a dashboard |
| `backup:pgbackrest` | Implemented | The same with pgBackRest for Alpine (musl) PostgreSQL images: weekly full and nightly differential backups. One of the two per project |
| `queue:rabbitmq` | Implemented | Worker pool, quorum queues, retries, DLQ, scheduler |
| `scheduler:leader` | Implemented | Redis lease with renewal and failover |
| `dedupe:redis` | Implemented | Success markers with fail-closed checks |
| `compression:gzip` | Implemented | Bounded gzip queue payloads |
| `media` | Implemented | Authenticated uploads, private reads, PostgreSQL metadata |
| `media-provider:minio` | Implemented | MinIO, imgproxy, nginx cache |
| `media-provider:r2` | Implemented | Standalone Cloudflare R2, original images only |
| `search:meilisearch` | Implemented | Public query API, internal indexing, Meilisearch container |
| `search-sync:rabbitmq` | Implemented | Queue-backed async indexing with worker retries and DLQ |
| `sync:library` | Implemented | Go/Rust versioned Library API and desktop offline outbox with retries/manual conflicts |
| `pagination` | Implemented | Signed HMAC cursors, offset helpers, caps, metadata |
| `observability` | Implemented for Go, Rust, and Next.js | Variant-less. Go, Rust, and Next.js bases instrument against the OTel API (server span per request continuing `traceparent`, `http.server.request.duration`, `http.server.active_requests`, rate-limit and unknown-JSON-field counters, `trace_id`/`span_id` on log lines); the overlay adds the OTel Go 1.48 SDK, OTLP/HTTP export of traces and metrics, and Go runtime metrics, or the OTel Rust 0.33 SDK with process CPU, memory, and open file descriptor metrics, or the OTel JS 3.2 SDK with Node.js event-loop metrics. Next.js has no rate-limit or unknown-JSON-field counters; its server-side fetches send `traceparent` to the configured API only, so one trace spans web and API. Export is off until `OTEL_EXPORTER_OTLP_ENDPOINT` is set; `OTEL_SDK_DISABLED` is honoured; sampler `parentbased_traceidratio`. Every process has its own `service.instance.id`, a random UUID unless `OTEL_RESOURCE_ATTRIBUTES` sets one; that variable replaces nothing else the app sets. In Go the overlay adds the exporters to `go.mod`, so `smokeforge remove` needs 0.4.0 or newer. Go and Rust dependency overlays (PostgreSQL, Redis, RabbitMQ and scheduler, Meilisearch, object storage, Google OAuth) add client, producer, consumer, and scheduled-run spans, plus PostgreSQL pool metrics. Also ships SLO burn-rate and saturation alert rules, a golden-signals dashboard, and drop-in folders in `deploy/observability`; with `docker`, a local `grafana/otel-lgtm` 0.44.0 (development only) loads them. See [smokeforge-registry#33](https://github.com/BoatengPeter/smokeforge-registry/issues/33) [#36](https://github.com/BoatengPeter/smokeforge-registry/issues/36), [#37](https://github.com/BoatengPeter/smokeforge-registry/issues/37), [#38](https://github.com/BoatengPeter/smokeforge-registry/issues/38), [#39](https://github.com/BoatengPeter/smokeforge-registry/issues/39), [#41](https://github.com/BoatengPeter/smokeforge-registry/issues/41), and [#53](https://github.com/BoatengPeter/smokeforge-registry/issues/53) |
| `error-tracking:sentry` | Implemented for Go, Rust, and Next.js | Independent of `observability`. One Sentry event per panic, per unexpected error, and in Go and Rust per failed job attempt and scheduled run, with release, `APP_ENV`, `request_id`, route, and the OTel trace ID when there is one; nothing is sent without `SENTRY_DSN`. No PII, headers, bodies, or Sentry tracing; the log baseline's redaction applies. Next.js also reports browser errors (`NEXT_PUBLIC_SENTRY_DSN`), and `ci:github` uploads its source maps when `SENTRY_AUTH_TOKEN` is set. `smokeforge remove` needs a version newer than v0.3.13. See [smokeforge-registry#42](https://github.com/BoatengPeter/smokeforge-registry/issues/42) |

## Backend options — provisional

| Stack ID (provisional) | Language | Framework | Status |
| --- | --- | --- | --- |
| `rust/axum` | Rust | Axum, SQLx/Postgres, JWT, email/OAuth, TOTP, Redis, RabbitMQ, Meilisearch, S3 media, Docker, CI | Implemented |
| `python/fastapi` | Python | FastAPI candidate | Provisional |

The Rust base includes `src/response.rs` with success helpers, RFC 9457
`ProblemDetails`, typed field errors, and automatic `instance`/`request_id`
context. `src/error.rs` owns the application error and delegates HTTP mapping to
the response layer. `src/telemetry.rs` and `src/request_id.rs` implement the
same log baseline as Go and Next.js: JSON lines on stdout, validated
`X-Request-ID` on the request span so every line of a request carries
`request_id`, a startup and a shutdown line, and an invalid `LOG_LEVEL` fails
startup. `src/request_log.rs` writes one `http request` line per request inside
the request span (Axum route pattern, status-based level, `duration_ms`,
`client.address` through `TRUSTED_PROXIES`, `LOG_REQUESTS`), the JSON and
console formats are redacted at any depth, and a panic hook logs every panic
with its stack (`panic recovered` inside a request, `panic` outside one).
`src/request_telemetry.rs` opens that request span through `tower-http`'s trace
layer and `tracing-opentelemetry` 0.34, and records the same HTTP metrics as Go;
`observability` adds the OpenTelemetry SDK and OTLP/HTTP export. SQLx queries use compile-time macros with committed offline
metadata, and PostgreSQL-backed tests cover migrations and the auth flow. Rust
overlays cover TOTP login/recovery, email
verification/reset, Google OAuth, Redis dedupe, scheduler leadership, RabbitMQ
search sync, retry queues, and imgproxy/nginx minio transformations.

## Mobile

| Stack ID | Platform | UI | Status |
| --- | --- | --- | --- |
| `android/compose` | Kotlin/Android | Jetpack Compose, Hilt, Retrofit, DataStore | Implemented |
| `ios/swiftui` | Swift/iOS | SwiftUI, XcodeGen, Swift Testing | Implemented |

The Android base is a modular Compose app with build-logic convention plugins,
Hilt/KSP, Retrofit/OkHttp, encrypted DataStore tokens, email/password auth with
refresh rotation, debug/staging/release variants, R8, project-scoped Kotlin and
Android skills, and fullstack `apps/android` composition. The iOS base uses
SwiftUI, local Swift packages, XcodeGen, Keychain, and Swift Testing on macOS CI,
and fullstack `apps/ios` composition. Both can coexist in an API-backed mobile
workspace. Offline sync, OAuth, and TOTP are future overlays.

## Desktop

| Stack ID | Framework | Status |
| --- | --- | --- |
| `desktop/electron` | Electron + React + TypeScript | Implemented |
| `desktop/gpui` | GPUI | Deferred |
| `desktop/egui` | eframe/egui + Rust | Implemented |

The egui base is a Cargo workspace with `core`, `api-client`, `storage`, `app`,
and `desktop` crates. It uses exact-pinned egui/eframe 0.37, rusqlite/refinery,
eframe layout persistence, egui_tiles, English and Spanish locales, and
`egui_kittest`/Rust skills. Generate it with
`--kind desktop --stack desktop/egui --preset desktop-egui`. Fullstack egui
composition is tracked separately.

Both Rust desktop bases (egui and GPUI) share one design system: a light and a
dark Smokeforge palette with WCAG-tested contrast (plus high contrast in
egui), the embedded Inter font, code-drawn icons (egui) or GPUI Kit Lucide
icons (GPUI), reusable components, and documented app states (startup
failure, database unavailable, not found, degraded notices, confirmations).
Each generated app's `DESIGN.md`, `docs/UI.md`, and `docs/STATES.md` explain how
to extend them.

The Electron base uses React + Vite + TypeScript, a sandboxed renderer, a typed
Zod-validated preload IPC bridge, electron-vite, and electron-builder. The
default `desktop` preset includes TanStack Query, Zustand, and SQLite; Playwright
Electron and GitHub Actions are optional. Package manager is selectable (pnpm,
npm, or bun).

In the Electron renderer, ESLint rejects native controls and `native-select`, as in
Next.js. Dates use `Intl` through one shared formatter; `VITE_APP_LOCALE` (`en-US`)
and `VITE_APP_TIME_ZONE` (`UTC`) are fixed at build time.

| Desktop stack | Dev reload | Command |
| --- | --- | --- |
| `desktop/electron` | electron-vite 6 `--watch`: renderer HMR/React Fast Refresh, preload reload, main restart; dev-only CSP from `src/shared/csp.ts` | `make dev`, `make dev-inspect` |
| `desktop/egui` | cargo-watch 8.5.3 rebuild + restart | `make dev-tools` once, then `make dev`, `make watch-check`, `make watch-test` |
| `desktop/gpui` | cargo-watch 8.5.3 rebuild + restart | `make dev-tools` once, then `make dev`, `make watch-check`, `make watch-test` |

## Infrastructure

| Area | Default | Status |
| --- | --- | --- |
| Containers | Docker, multi-stage, non-root | Implemented for Next and Go |
| CI | GitHub Actions | Implemented for Next and Go |
| Database | Postgres 17 | Implemented for Next and Go |
| Cache | Redis | Deferred for Next |
| Queue | RabbitMQ (backend stacks) | Deferred for Next |
| Storage/search | MinIO/imgproxy/nginx, R2, Meilisearch | Implemented for Go; Elasticsearch deferred |
| Registry | GitHub release tarball + SHA-256 | Implemented |

## Registry format

- Single registry repository with a manifest, templates, overlays, and tests.
- Releases publish `registry.tar.gz` (top-level `registry/`) and `registry.sha256`.
- Projects pin registry tag/commit and template/overlay checksums.
- Templates and overlays are declarative data; no executable hooks.

## Platform support

Linux, macOS, and Windows on amd64/arm64. CI tests on all three operating systems,
cross-compiles all six release targets, and runs `govulncheck`.

## Related documentation

- [README](README.md)
- [Registry manifest](docs/registry/manifest.md)
- [Overlay model](docs/registry/overlays.md)
- [Cross-platform compatibility](docs/development/cross-platform.md)
- [Security](SECURITY.md)
- [Roadmap](docs/development/roadmap.md)
- Registry repository: https://github.com/BoatengPeter/smokeforge-registry
