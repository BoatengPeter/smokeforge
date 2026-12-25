# Features

What Smokeforge does today and what is planned. **done** means it is released
and tested; **planned** means it is not built yet. Update this table in the same
change as the code. Versions and per-overlay detail live in
[STACKS.md](STACKS.md).

| Feature | Status | Where |
| --- | --- | --- |
| Create a project from the template registry (`new`), with flags or an interactive wizard | done | `internal/cli`, `internal/tui`, [docs/architecture/cli.md](docs/architecture/cli.md) |
| Atomic generation: validate first, build in a staging folder, then rename | done | `internal/engine`, [docs/architecture/generation-engine.md](docs/architecture/generation-engine.md) |
| Add and remove features in an existing project, with backups and automatic rollback | done | `internal/engine`, [docs/architecture/project-state.md](docs/architecture/project-state.md) |
| Project state and lockfile with file hashes; drift detection | done | `internal/project` |
| Versioned remote registry: checksum check, safe extraction, offline cache (`registry update`, `registry info`) | done | `internal/registry`, [docs/registry/manifest.md](docs/registry/manifest.md) |
| Declarative overlays: files, anchors, table rows, edits to workspace root files, JSON/YAML/TOML patches, dependencies, env; no template code runs | done | `internal/patch`, `internal/render`, [docs/registry/overlays.md](docs/registry/overlays.md) |
| Browse the registry (`list stacks`, `list features`) | done | `internal/cli` |
| Check the local environment (`doctor`) | done | `internal/cli` |
| Self-update to a release (`update`) | done | `internal/selfupdate` |
| Shell completion (`completion`) | done | `internal/cli` |
| Release builds for Linux, macOS and Windows, amd64 and arm64, with checksums | done | `.goreleaser.yaml`, [DEPLOYMENT.md](DEPLOYMENT.md) |
| Next.js web template | done | [STACKS.md](STACKS.md#frontend--nextjs) |
| Go/Gin API in four architectures | done | [STACKS.md](STACKS.md#backend--gogin) |
| Rust/Axum API | done | [STACKS.md](STACKS.md#backend-options--provisional) |
| Fullstack and workspace projects: API with web, desktop and mobile apps | done | [docs/architecture/fullstack.md](docs/architecture/fullstack.md), [docs/architecture/workspace.md](docs/architecture/workspace.md) |
| Android Compose and iOS SwiftUI apps | done | [STACKS.md](STACKS.md#mobile) |
| Electron and egui desktop apps | done | [STACKS.md](STACKS.md#desktop) |
| Logs in every base; opt-in OpenTelemetry (`observability`) and Sentry (`error-tracking:sentry`) | done | [STACKS.md](STACKS.md), [docs/production.md](docs/production.md) |
| PostgreSQL backups with restore runbooks (`backup:wal-g`, `backup:pgbackrest`) | done | [docs/production.md](docs/production.md#2-save-the-backup-encryption-key) |
| Every generated project has a root `DEPLOYMENT.md` checklist and `FEATURES.md` | planned | Registry templates |
| Python/FastAPI API | planned | [STACKS.md](STACKS.md#backend-options--provisional) |
| GPUI desktop app | planned | [STACKS.md](STACKS.md#desktop) |
| `smokeforge install` | planned | [docs/development/roadmap.md](docs/development/roadmap.md) |
| Homebrew tap | planned | [PUBLISHING.md](PUBLISHING.md#8-homebrew-when-the-tap-exists) |
| Desktop OAuth sign-in and auto-update | planned | Registry issues #6 and #7 |
