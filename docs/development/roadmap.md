# Roadmap

**Status:** M1, M2, the M4 lifecycle, M5 release engineering, and the standalone
Electron desktop base are complete. M3 has Next.js, the Go/Gin backend, the
Rust/Axum backend, and the Android Compose and iOS SwiftUI bases with
project-scoped skills; Python and remaining backend overlays remain pending.

## Milestones

### M1 — Foundation _(complete)_

Deliver a working CLI that can load, validate, cache, and inspect a registry.

- [x] Repository scaffold, module, Makefile, CI, docs
- [x] Cobra entrypoint and `version` command
- [x] Manifest schema, strict loading, validation
- [x] Local registry source
- [x] Remote registry tarball: checksum verification, safe extraction, cache
- [x] `registry info`, `registry update`
- [x] `list stacks`, `list features`
- [x] `doctor`
- [x] Unit tests for all of the above; lint clean

**Acceptance:** `smokeforge list stacks --registry <dir>` prints a validated
manifest; a remote registry served by a test server is verified, cached, and
usable offline.

### M2 — Single-target generation _(complete)_

- [x] `internal/resolve`: kinds, limits, variants, requires/conflicts, plan order
- [x] `internal/render`: strict templates, variables, file modes, function map
- [x] `internal/patch`: anchors, markers, JSON/YAML/TOML, dependency adapters, env
- [x] `internal/project`: `.smokeforge.json`, lockfile, file hashes
- [x] `internal/engine`: preflight, staging, atomic commit, dry-run, env, git init
- [x] `new` flags + interactive Charm-style wizard
- [x] Integration test: generate from `testdata/registry` and run `go build ./...`

**Acceptance met:** a single-target project is generated atomically with state,
lockfile, `.env`, optional git initialization, and a buildable Go fixture.

### M3 — Registry content and overlays _(in progress)_

The Next.js template and the Go/Gin backend are implemented. The Go slice has
four architecture bases, PostgreSQL/sqlc/goose, JWT auth, TOTP, Redis cache,
RabbitMQ queue/scheduler, leader election, dedupe, compression, image media,
Meilisearch search, RabbitMQ search index sync, signed pagination, Docker, CI,
Swagger UI, all 17 Go skills, the Rust/Axum base, and the Android Compose and
iOS SwiftUI bases with project-scoped skills and mobile fullstack wiring.
Python and remaining backend overlays are still pending.

- [ ] Registry repo governance, layout, release process
- [x] Go/Gin bases: `go/gin-flat`, `go/gin-layered`, `go/gin-hexagonal`, `go/gin-ddd`
- [x] Go overlays: `database:postgres`, `auth:jwt`, `totp`, `docker`, `ci:github`
- [x] Rust base: `rust/axum` with SQLx/Postgres, JWT, Docker, CI, and Rust skills
- [ ] Base templates: `python/fastapi`, `desktop/gpui`
- [x] Android base: `android/compose` with Hilt, Retrofit, encrypted DataStore, auth, and CI
- [x] iOS base: `ios/swiftui` with XcodeGen, SwiftUI, Keychain, and macOS CI
- [x] Fullstack mobile: repeatable `--mobile` adds `apps/android` and/or `apps/ios`
- [x] Optional-web mobile fullstack: API + mobile via `workspace/mobile`
- [x] Composable workspace: `--kind workspace` with optional API and optional web/desktop/mobile lanes
- [x] Desktop base: `desktop/electron` with secure IPC, SQLite, TanStack, Zustand, and Playwright
- [x] Overlays: `cache:redis`, `queue:rabbitmq`, `scheduler:leader`, `dedupe:redis`, `compression:gzip`, `media`, `media-provider:minio`, `media-provider:r2`, `search:meilisearch`, `search-sync:rabbitmq`, `pagination`
- [ ] Contract tests for every overlay×base pair
- [ ] Native build matrix in registry CI
- [x] Every generated project has a root `DEPLOYMENT.md` checklist and a
      `FEATURES.md` filled from its overlays (registry #72, v0.18.0)

**Acceptance:** every declared stack builds standalone; every feature overlay
applies to every supported base and the result builds.

### M4 — Lifecycle and fullstack _(complete for API + web + mobile)_

- [x] `add` / `remove` with drift detection, backups, automatic rollback
- [x] `doctor` project-state drift checks
- [ ] `remove` in workspace and fullstack projects (#7)
- [ ] `install` per-stack idempotent setup
- [ ] Toolchain checks in `doctor`
- [x] `workspace/fullstack` root base
- [x] Multi-target monorepo generation (`apps/api`, optional `apps/web`, `apps/android`, `apps/ios`, `apps/desktop`)
- [x] Client API-URL wiring (`API_URL` + BFF, Android BuildConfig, iOS project.yml/Info.plist, desktop main-process session)
- [x] Root compose/CI aggregation, including conditional Android/iOS CI jobs
- [x] Composable workspace root with cross-cutting skills and agent routing
- [ ] End-to-end matrix for every fullstack combo

**Acceptance (lifecycle):** generate, add, and remove reversible features;
drifted files block mutation; failures restore backups and leave state unchanged.
Fullstack/install acceptance remains pending.

### M5 — Release _(engineering complete; publishing pending)_

- [x] goreleaser: Linux/macOS/Windows, amd64/arm64
- [x] Tag-triggered draft release workflow with checksums
- [x] Version metadata via ldflags plus `go install` build-info fallback
- [x] `go install`, prebuilt archive, and release documentation
- [x] Cross-platform CI matrix and six-target cross-compilation
- [x] `govulncheck`, registry URL/redirect hardening, security policy
- [ ] Homebrew tap creation and publishing
- [ ] Registry release assets (deferred with M3)
- [ ] v1.0.0 release

**Acceptance (prepared):** snapshot builds produce six archives and checksums;
the version command reports injected commit/date. Actual publishing is pending a
tag, release review, Homebrew tap, and the remaining v1 scope.

## v1 scope summary

| Area | Included |
| --- | --- |
| Kinds | backend, frontend, mobile, desktop, fullstack |
| Backends | Go (chi), Rust (axum), Python (FastAPI) |
| Frontend | Next.js |
| Mobile | SwiftUI iOS, Jetpack Compose Android |
| Desktop | GPUI, EGUI |
| Features | Postgres, Redis cache, RabbitMQ queue/scheduler, leader election, dedupe, compression, JWT auth, TOTP, image media, Meilisearch search, RabbitMQ search sync, signed pagination, Docker, GitHub Actions CI |
| Lifecycle | new, add, remove, install, list, registry, doctor |

## Pending decisions (future templates)

These remain open for Python and remaining overlays:

- Python HTTP framework and project layout.
- Python database, Redis, and queue conventions.
- Remaining backend overlays and cross-target feature wiring.
- Dependency management and formatting conventions inside future generated apps.

Stack IDs in the manifest are provisional until these discussions conclude.
The CLI foundation does not depend on their outcome.

## Out of v1

- SSE helper overlays
- MySQL and SQLite database variants
- Redis Streams queue variant
- Third-party registries and template signing
- Three-way template upgrades / `smokeforge update`
- Adding new client targets after creation (`add` of stacks)
- `smokeforge recreate --from-lock`

These are candidates for v1.1+; none are designed yet.

Done: the log baseline for Go, Rust, and Next.js. Its shared format, startup
and shutdown lines, and request IDs are
[smokeforge-registry#34](https://github.com/BoatengPeter/smokeforge-registry/issues/34);
the request log line, redaction, and panic logging are
[#35](https://github.com/BoatengPeter/smokeforge-registry/issues/35).
`observability` is done for Go (all four architectures,
[smokeforge-registry#36](https://github.com/BoatengPeter/smokeforge-registry/issues/36)),
Rust
([#37](https://github.com/BoatengPeter/smokeforge-registry/issues/37)), and
Next.js
([#38](https://github.com/BoatengPeter/smokeforge-registry/issues/38)):
API-only instrumentation in the bases, SDK and OTLP/HTTP overlays, and a
fake-receiver contract harness that diffs what the stacks emit. In a workspace,
one request through the web app is one trace across web and API. Dependency
spans are [#39](https://github.com/BoatengPeter/smokeforge-registry/issues/39) and
[#40](https://github.com/BoatengPeter/smokeforge-registry/issues/40). The local
Grafana stack, SLO alerts, dashboards, backup monitoring, and the migration guide
for older projects are
[#41](https://github.com/BoatengPeter/smokeforge-registry/issues/41).
`error-tracking:sentry` for Go, Rust, and Next.js is
[#42](https://github.com/BoatengPeter/smokeforge-registry/issues/42).

## Guiding constraints

- Do not trade reproducibility for convenience.
- Do not execute template-provided code.
- Prefer composable overlays over preset matrices.
- Keep the CLI single-binary and cross-platform.
- Every new behavior ships with tests and docs.
