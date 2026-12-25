# Features

What Smokeforge does today and what is planned. **Done** means it is released
and tested; **Planned** means it is not built yet. Update this table in the same
change as the code. Versions and per-overlay detail live in
[STACKS.md](STACKS.md).

| Feature | Status | Where |
| --- | --- | --- |
| Create a project from the template registry (`new`), with flags or an interactive wizard | Done | `internal/cli`, `internal/tui`, [docs/architecture/cli.md](docs/architecture/cli.md) |
| Atomic generation: validate first, build in a staging folder, then rename | Done | `internal/engine`, [docs/architecture/generation-engine.md](docs/architecture/generation-engine.md) |
| Add and remove features in an existing project, with backups and automatic rollback | Done | `internal/engine`, [docs/architecture/project-state.md](docs/architecture/project-state.md) |
| Project state and lockfile with file hashes; drift detection | Done | `internal/project` |
| Versioned remote registry: checksum check, safe extraction, offline cache (`registry update`, `registry info`) | Done | `internal/registry`, [docs/registry/manifest.md](docs/registry/manifest.md) |
| Declarative overlays: files, anchors, JSON/YAML/TOML patches, dependencies, env; no template code runs | Done | `internal/patch`, `internal/render`, [docs/registry/overlays.md](docs/registry/overlays.md) |
| Browse the registry (`list stacks`, `list features`) | Done | `internal/cli` |
| Check the local environment (`doctor`) | Done | `internal/cli` |
| Self-update to a release (`update`) | Done | `internal/selfupdate` |
| Shell completion (`completion`) | Done | `internal/cli` |
| Release builds for Linux, macOS and Windows, amd64 and arm64, with checksums | Done | `.goreleaser.yaml`, [DEPLOYMENT.md](DEPLOYMENT.md) |
| Next.js web template | Done | [STACKS.md](STACKS.md#frontend--nextjs) |
| Go/Gin API in four architectures | Done | [STACKS.md](STACKS.md#backend--gogin) |
| Rust/Axum API | Done | [STACKS.md](STACKS.md#backend-options--provisional) |
| Fullstack and workspace projects: API with web, desktop and mobile apps | Done | [docs/architecture/fullstack.md](docs/architecture/fullstack.md), [docs/architecture/workspace.md](docs/architecture/workspace.md) |
| Android Compose and iOS SwiftUI apps | Done | [STACKS.md](STACKS.md#mobile) |
| Electron and egui desktop apps | Done | [STACKS.md](STACKS.md#desktop) |
| Logs in every base; opt-in OpenTelemetry (`observability`) and Sentry (`error-tracking:sentry`) | Done | [STACKS.md](STACKS.md), [docs/production.md](docs/production.md) |
| PostgreSQL backups with restore runbooks (`backup:wal-g`, `backup:pgbackrest`) | Done | [docs/production.md](docs/production.md#2-save-the-backup-encryption-key) |
| Every generated project has a root `DEPLOYMENT.md` checklist and `FEATURES.md` | Planned | Registry templates |
| Python/FastAPI API | Planned | [STACKS.md](STACKS.md#backend-options--provisional) |
| GPUI desktop app | Planned | [STACKS.md](STACKS.md#desktop) |
| `smokeforge install` | Planned | [docs/development/roadmap.md](docs/development/roadmap.md) |
| Homebrew tap | Planned | [PUBLISHING.md](PUBLISHING.md#8-homebrew-when-the-tap-exists) |
| Desktop OAuth sign-in and auto-update | Planned | Registry issues #6 and #7 |
