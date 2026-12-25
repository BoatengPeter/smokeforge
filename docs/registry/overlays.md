# Overlay and patch model

**Status:** implemented for creation and reversible removal. `add`/`remove`,
drift checks, backups, and rollback are available for single-target projects.

## Why overlays

A base template provides a working project for one stack. Features are layered on
top as overlays. This avoids a combinatorial preset matrix while keeping every
generated project buildable and reviewable.

Overlays are **declarative data**. They cannot execute commands. The CLI is the
only component that writes files.

## Base template contract

A base template must:

1. Build and pass its own tests before any overlay is applied.
2. Include anchors at every extension point overlays may need.
3. Keep dependency declarations in standard manifests (`go.mod`, `Cargo.toml`,
   `pyproject.toml`, `package.json`).
4. Avoid generated secrets in committed files.
5. Declare variables in `template.yaml`.
6. Put renderable content under `files/`; `.tmpl` files are rendered, other files
   are copied verbatim.

Anchors are comments that survive formatting:

```go
// smokeforge:anchor imports
import (
    "net/http"
)
```

```python
# smokeforge:anchor routers
```

```yaml
# smokeforge:anchor services
services: {}
```

Rules:

- An anchor must match exactly once per file. Zero or multiple matches abort
  generation.
- Anchor lines are preserved in generated output.
- Overlays never edit anchor lines; they insert marked blocks before or after
  them.

## Overlay manifest

```yaml
id: logging/basic
name: Basic logging
files: files
ops:
  - addFiles:
      - path: logger.go.tmpl
        dest: internal/log/logger.go
  - insertAfter:
      file: main.go
      anchor: imports
      marker: logging:basic
      content: '"example.com/app/internal/log"'
  - env:
      key: LOG_LEVEL
      example: info
```

### Fields

| Field | Required | Meaning |
| --- | --- | --- |
| `id` | yes | Human-readable overlay ID (typically `feature:variant`). |
| `name` | no | Human-readable label. |
| `files` | no | Source directory for `addFiles`; defaults to `files`. |
| `ops` | yes | Ordered declarative operations. |

Feature applicability, variants, dependency ordering, and conflicts live in the
registry manifest (`feature.kinds`, `feature.stacks`, `requires`, `conflicts`,
and the feature/variant `overlays` maps), not in the overlay file.

## Operation types

Every item in `ops` must set exactly one operation.

### `addFiles`

Copies rendered files from the overlay directory into the project.

```yaml
- addFiles:
    - {path: internal/db/db.go.tmpl, dest: internal/db/db.go}
    - {path: migrations/0001_init.sql, dest: migrations/0001_init.sql}
```

Fields: `path` (relative to the overlay's files directory), `dest` (rendered
destination path), and optional `overwrite` (default `false`). Destinations must
not already exist unless `overwrite: true`. Source `.tmpl` files are rendered.

### `insertBefore` / `insertAfter`

Inserts a rendered block adjacent to an anchor, wrapped in markers:

```go
// smokeforge:begin logging:basic
import "example.com/app/internal/log"
// smokeforge:end logging:basic
```

```yaml
- insertAfter:
    file: main.go
    anchor: imports
    marker: logging:basic
    content: '"example.com/app/internal/log"'
```

Fields: `file`, `anchor`, optional `marker` (defaults to the overlay ID), and
`content` (rendered as a template). The block inherits the anchor line's
indentation. Comment syntax is chosen from the file extension (`//`, `#`, `--`,
or `<!-- -->`).

Applying the same marker twice is a no-op. Multiple overlays may insert at the
same anchor; each keeps its own marker.

### `insertRow`

Adds one row to a Markdown table. The marker comments of `insertBefore` and
`insertAfter` take lines of their own, which would end the table, so this
operation puts its marker inside the row's last cell:

```yaml
- insertRow:
    file: FEATURES.md
    anchor: features
    content: "| Redis cache | done | `internal/cache` | Needs `REDIS_URL` |"
```

```markdown
| Feature | Status | Where | Notes |
| --- | --- | --- | --- |
| Redis cache | done | `internal/cache` | Needs `REDIS_URL` <!-- smokeforge:row cache:redis --> |
<!-- smokeforge:anchor features -->
```

The fields are those of `insertBefore`. The file must be a `.md` file, `content` must
render to one line that starts and ends with `|`, and the anchor must be directly
below a table row. Rows keep the order in which overlays are applied. Applying
the same marker twice is a no-op, and removal deletes that one line.

### `scope: project`

`insertBefore`, `insertAfter`, and `insertRow` accept `scope: project`. The `file`
is then relative to the project root instead of the app, so an app's overlay in a
workspace can fill its section of a shared file. No other operation accepts
`scope`: an app's overlay never creates or deletes files outside its app.

```yaml
- insertBefore:
    file: DEPLOYMENT.md
    anchor: deployment-api
    scope: project
    content: "- [ ] Set the secrets in [AUTH.md]({{.target_prefix}}docs/AUTH.md)."
```

- In a standalone project the app is the project root, so this edits the same
  file as without `scope`, and `smokeforge remove` reverts it.
- In a workspace these inserts run after every app and the root are generated, in
  target order. The root template, or a root overlay, must provide the file and
  the anchor.
- `target_prefix` is the app's path from the project root with a trailing slash,
  such as `apps/api/`. It is empty in a standalone project. Every template can use
  it, so a base file can also tell whether it is part of a workspace:
  `{{if .target_prefix}}...{{end}}`.
- In a workspace the marker starts with the app, such as `apps/api:auth:jwt`,
  because two apps can select the same feature.

`insertRow`, `scope`, and `target_prefix` need smokeforge 0.5.0. Older versions
reject the overlay, so a registry that uses them must set `minCliVersion`.

### `patchJSON`

Set, merge, append, or delete a value at a dot-separated path:

```yaml
- patchJSON:
    file: package.json
    op: set            # set | merge | append | delete
    path: dependencies.ioredis
    value: "^5.4.1"
```

Objects are created along missing `set` paths. `merge` combines nested objects.
`append` requires an array target. The document is re-marshaled with two-space
indentation and validated.

### `patchYAML`

Node-preserving YAML edits for compose files and workflows:

```yaml
- patchYAML:
    file: deploy/docker-compose.yml
    op: set
    path: services.redis
    value:
      image: redis:7-alpine
      ports: ["6379:6379"]
      volumes: ["redis-data:/data"]
```

Comments and key order are preserved by editing the YAML node tree. Supports
`set`, `merge`, `append`, and `delete`.

### `patchTOML`

TOML edits for `Cargo.toml` and `pyproject.toml`:

```yaml
- patchTOML:
    file: Cargo.toml
    op: set
    path: dependencies.redis
    value: {version: "0.27", features: ["tokio-comp"]}
```

The file is decoded, patched, re-encoded, and re-parsed. Invalid output aborts
the operation.

### `addDependency`

Language-aware dependency edits:

```yaml
- addDependency:
    file: go.mod
    module: github.com/redis/go-redis/v9
    version: v9.7.0
```

```yaml
- addDependency:
    file: Cargo.toml
    module: redis
    version: "0.27"
    features: [tokio-comp]
```

Adapters:

| File | Behavior |
| --- | --- |
| `go.mod` | `golang.org/x/mod/modfile`; adds a require entry. |
| `package.json` | Adds or updates `dependencies[module]`. |
| `pyproject.toml` | Appends `module==version` to `project.dependencies`. |
| `Cargo.toml` | Adds a version string or a table with `features`. |

An existing dependency with a different version is an error; an identical entry
is a no-op.

### `env`

Records an environment variable consumed by the generated project:

```yaml
- env:
    key: REDIS_URL
    example: redis://localhost:6379
    secret: false
```

The engine aggregates entries into `.env.example` and `.env`. `secret: true`
generates a random value for `.env` while keeping the example placeholder. `.env`
and `.smokeforge/` are added to `.gitignore`.

## Ordering

1. Overlays are topologically sorted by feature `requires`; ties keep the user's
   selection order.
2. Operations within an overlay run in declared order.
3. All paths, anchors, and operations are validated as they are applied. Any
   failure aborts the staged generation and leaves the target untouched.

## Path and archive safety

- Overlay and destination paths must be relative, clean, forward-slash paths that
  do not escape their root.
- Template directories reject symlinks and non-regular files.
- Registry archives reject traversal, links, devices, and oversized entries.

## Removal and mutation

`smokeforge remove` excises marked blocks and deletes overlay-added files, and
the directories this leaves empty, when the project has not
[drifted](../architecture/project-state.md#drift-detection). In a Markdown file that
overlays only insert into, users can edit everything around the blocks and tick
checkboxes inside them. Environment keys tracked in
`.smokeforge.json` are removed from `.env` and `.env.example`.

Automatic removal is limited to:

- `addFiles`
- `insertBefore` / `insertAfter` / `insertRow`
- `env`
- `addDependency`
- `patchJSON` / `patchYAML` / `patchTOML`

The last two restore the values recorded in `.smokeforge.json` when the overlay was
applied. Removal refuses when one of them was changed by hand, or when an older CLI
applied the overlay without recording them. An overlay must not replace a TOML or
YAML date, which cannot be recorded. Removal runs in reverse application order inside a backup-protected
transaction.

## Authoring checklist

Before submitting an overlay to the registry:

- [ ] It applies cleanly to every stack declared in the manifest overlay map.
- [ ] Every anchor used exists exactly once in each supported base.
- [ ] Dependency additions use `addDependency` where possible.
- [ ] Inserted code blocks are marked and compile.
- [ ] `.env.example` entries are documented and referenced by generated code.
- [ ] Contract tests pass for each supported base.
- [ ] A representative generated project builds and passes tests.

## Worked example: Go + logging

Base `test/plain` exposes:

```go
// main.go
import (
    "fmt"
    // smokeforge:anchor imports
)
```

Overlay `logging/basic` adds `internal/log/logger.go`, inserts `"os"` after the
`imports` anchor, inserts `_ = os.Args` after an `after-print` anchor, and adds
`LOG_LEVEL` to the environment files. The generated `main.go` contains:

```go
// smokeforge:begin logging:basic
"os"
// smokeforge:end logging:basic
```

The full fixture lives in `testdata/registry/` and is exercised by the
integration test.

## Related documents

- [Registry manifest](manifest.md)
- [Generation engine](../architecture/generation-engine.md)
- [Project state](../architecture/project-state.md)
