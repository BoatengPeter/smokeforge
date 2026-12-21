# 0005 — Record structured changes so `remove` can reverse them

- Status: Accepted
- Date: 2026-12-21

## Context

`remove` refuses any overlay that uses `addDependency`, `patchJSON`,
`patchYAML`, or `patchTOML`, because nothing records what those operations
changed. Registry overlays therefore choose between being removable and keeping
the base lean: the Go base pins the OpenTelemetry SDK only so that
`observability` never edits `go.mod`
([smokeforge#5](https://github.com/BoatengPeter/smokeforge/issues/5)).

Four facts about the current code shape the answer:

1. **Drift is a whole-file hash.** `go mod tidy` rewrites a generated `go.mod`,
   which then counts as drifted, so `remove` already refuses there, even for
   overlays that never touched the file.
2. **State is decoded strictly.** An unknown field in `.smokeforge.json` is a
   parse error in every released CLI, so a new field is a format change.
3. **Overlays can share a value.** Adding a Go module or npm package that is
   already present at the same version succeeds without a change.
4. **Patches reformat.** JSON and TOML files are parsed and marshalled again, so
   a line or a byte range cannot identify a change later.

## Decision

### Record

Each applied overlay gains a `changes` list, in application order. One entry is
one leaf:

```json
{"file": "go.mod", "path": ["go.opentelemetry.io/otel/sdk"],
 "before": null, "after": {"value": "v1.48.0"}}
```

- The file name gives the format.

- `before` is `null` when the key was absent, and `{"value": …}` otherwise, so an
  absent key and an explicit null stay distinct.
- `merge` is recorded as one entry per leaf it wrote. `append` records the
  element. `delete` records the prior value and a null `after`.
- An operation that finds its value already present is still recorded, with equal
  `before` and `after`.
- A dependency's path is its module or package name, never a position.
- `parents` counts the objects that had to be created above the value.
- Changes to a file that the same overlay adds are not recorded: removal deletes
  the file, so it keeps the hash check.

A state that holds `changes` is written with `schemaVersion: 2`. The new CLI reads
versions 1 and 2, and names the version when it meets a newer one. CLIs released
before this one decode strictly before they check the version, so they refuse
such a project with `unknown field "changes"`. A project stays on version 1 until
an operation needs recording, and returns to it when no overlay holds changes.

### Detect drift by value

A file with recorded changes is compared by those values, not by its hash.
Reordering, reformatting, and unrelated edits to it are no longer drift. This
applies to `add`, `remove`, and `doctor` alike. All other files keep the hash, and so does a file that also holds inserted
blocks, or that an overlay without recorded changes touched.

`remove` refuses when a recorded value is neither its `after` nor already back at
its `before`, and names the file, the key, and both values. A key that is already
gone, such as a module `go mod tidy` dropped, needs no work.

### Reverse

For each overlay, in reverse application order, and each change in reverse order:

- If a later overlay that stays also recorded the key, the value stays, and that
  overlay's `before` becomes the removed one's. A shared dependency is deleted
  only with its last owner.
- If a later overlay that stays changed only part of the value, such as one element
  of a list this overlay set, `remove` refuses and asks to remove both.
- Otherwise restore `before`: write the prior value, or delete the key, and any
  parent object the overlay created that is now empty.

All results are computed in memory before the first write, so a refusal changes
nothing. The existing backup covers failures while writing.

`remove` does not run package managers. It prints the command that refreshes the
lockfile (`go mod tidy`, `pnpm install`, `cargo check`).

### Older projects

An overlay applied without `changes` is refused as today, unless it only patched
files that it added itself. Its prior values are unknown.

## Consequences

- Any overlay can add dependencies and stay removable. The registry can move the
  OpenTelemetry pins out of the Go base in a follow-up.
- `add` and `remove` work after `go mod tidy`, `pnpm install`, and formatters.
- Reversal restores values, not bytes: comments and key order lost when a TOML or
  JSON file was patched do not come back.
- `go mod tidy` can raise a module's version. That looks like a manual edit, so
  `remove` refuses and names it. Refusing is safer than deleting a version the
  user may have chosen.
- `add --force` keeps a value that was changed by hand, and the record too, so
  `remove` still refuses that feature until the value is restored.
- Date and time values, which JSON cannot represent, cannot be recorded. An
  overlay that replaces one fails to apply.
- Prior values are stored in `.smokeforge.json`. They come from manifests and
  config files that are committed already. `.env` is never recorded.
- After a project moves to version 2, everyone working on it needs the new CLI.

## Alternatives considered

- **Derive the inverse from the locked registry.** It needs no new state and
  would cover older projects, but the registry does not know the prior value a
  `set` replaced, or whether the user already had the dependency.
- **Keep a copy of each file from before the overlay.** Restoring it would discard
  every later edit, including other overlays'.
- **Add the field without a new version.** A CLI from this release on could then
  not tell a newer project apart from a damaged one.

## Approved with this decision

1. A project moves to `schemaVersion: 2` on first use.
2. Drift by value also applies to `add` and `doctor`.
3. `remove` refuses a dependency whose version changed.
