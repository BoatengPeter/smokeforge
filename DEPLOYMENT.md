# Before you go live

What to do and check before a Smokeforge release reaches users. Smokeforge ships
from two repositories, each with its own section:

- **The CLI** (this repository): Go binaries published as a GitHub release.
- **The template registry** (`BoatengPeter/smokeforge-registry`): a
  `registry.tar.gz` that every CLI downloads.

Each item says how to check it was done. The step-by-step commands live in
[PUBLISHING.md](PUBLISHING.md); this file links to them rather than repeating
them. Running an app that Smokeforge generated is a different job: each
generated project has its own `DEPLOYMENT.md`, and
[docs/production.md](docs/production.md) explains the settings they share.

> **Do not skip these two.**
>
> 1. **A registry change that the released CLI cannot parse ships last.** Release
>    the CLI first, raise `minCliVersion`, then tag the registry. Otherwise every
>    user's `smokeforge new` fails.
> 2. **Never delete a published tag.** Users and lockfiles pin it. Publish a
>    patch release instead.

## Licensing

- [ ] **Add a `LICENSE` file to both repositories before `v1.0.0`.** Neither
      repository has one yet, so by default nobody may reuse the code.
      Check: `ls LICENSE` in each repository.
- [ ] **Name the third-party licences that generated projects inherit.** The
      registry's `media:minio` overlay runs the MinIO server, which is AGPL-3.0;
      its docs do not say so yet.
      Check: `grep -ri agpl overlays/backend/*/media/minio` in the registry finds
      the note.

## The CLI

### Secrets and access

The release workflow needs no secret of its own. It uses the repository's
built-in `GITHUB_TOKEN`, with `contents: write`.

- [ ] **The person releasing can push tags and edit releases.**
      Check: `gh auth status` shows the account, and it has write access.
- [ ] **A manual goreleaser publish uses a short-lived token.** Only when
      Actions is unavailable: export `GITHUB_TOKEN`, and revoke it afterwards.
      Check: the token's expiry in GitHub settings.
- [ ] **`HOMEBREW_TAP_GITHUB_TOKEN` exists before Homebrew is switched on.** It
      is not set up yet; see [PUBLISHING.md §8](PUBLISHING.md#8-homebrew-when-the-tap-exists).
      Check: `gh secret list` shows it.

### Before tagging

- [ ] **`main` is clean and CI is green on Linux, macOS and Windows.**
      Check: `gh run list --branch main --limit 3`.
- [ ] **Tests, lint, vulnerability check and goreleaser config pass.**
      Check: the pre-flight commands in
      [PUBLISHING.md §3](PUBLISHING.md#3-pre-flight-verification) all exit 0.
- [ ] **The version follows the pre-1.0 policy.** `v0.x.y` only; `v1.0.0` waits
      for `install`, Homebrew and a licence.
      Check: `git tag --sort=-v:refname | head -3`.
- [ ] **CHANGELOG.md has a dated section for this version and claims nothing
      unshipped.**
      Check: `grep -n "## \[" CHANGELOG.md | head -3`.

### Publish

- [ ] **The tag is annotated and pushed; the workflow made a draft release.**
      Check: `gh release view "$VERSION" --json isDraft` shows `true`.
- [ ] **The draft has all six archives and `checksums.txt`.**
      Check: the asset list in [PUBLISHING.md §5](PUBLISHING.md#5-publish-via-the-release-workflow-recommended).
- [ ] **The draft is published and marked latest.**
      Check: `gh release list --limit 1` shows it as `Latest`.

### After publishing

- [ ] **Checksums match and both install routes report the version.**
      Check: [PUBLISHING.md §7](PUBLISHING.md#7-verify-the-published-release).
- [ ] **Self-update finds it.**
      Check: `smokeforge update --check` names the new version.
- [ ] **The current CLI version in PUBLISHING.md is updated.**
      Check: line 7 of PUBLISHING.md.

## The template registry

### Before tagging

- [ ] **CI on the registry's `main` is green.** CI builds and runs the generated
      projects, so this is the registry's real test.
      Check: `gh run list --repo BoatengPeter/smokeforge-registry --branch main --limit 3`.
- [ ] **`minCliVersion` covers every manifest field the registry now uses.** If a
      change needs a newer CLI, release it first (see the top of this file).
      Check: `grep minCliVersion manifest.yaml` in the registry, against
      `smokeforge version` of the oldest CLI you support.

### Publish

- [ ] **The tag is annotated and its message has a body: the release notes.** The
      workflow publishes that body and fails without one.
      Check: `git tag -l --format='%(contents:body)' "$TAG"` prints the notes.
- [ ] **Push the tag and nothing else.** No `gh release create`, which races the
      workflow, and no `git archive` tarball, which the CLI rejects.
      Check: `gh run list --repo BoatengPeter/smokeforge-registry --workflow=release.yml --limit 1`
      succeeded.
- [ ] **The release has `registry.tar.gz` and `registry.sha256`, and is latest.**
      Check: `gh release view "$TAG" --repo BoatengPeter/smokeforge-registry --json isDraft,assets`.

### After publishing

- [ ] **A real CLI downloads and lists it.** The `latest` link can lag about a
      minute.
      Check: `smokeforge registry update` prints the new tag, and
      `smokeforge list stacks --offline` succeeds.
- [ ] **The current registry version in PUBLISHING.md is updated.**
      Check: line 7 of PUBLISHING.md.

## When a release is broken

- [ ] **Still a draft:** delete it with `gh release delete "$VERSION" --yes`.
- [ ] **Published:** keep the tag. Mark the release as a pre-release or publish a
      patch, and note the problem in CHANGELOG.md.
      Check: `gh release view` of the fix shows `Latest`.

## Keep this file current

Any change that alters how Smokeforge is released updates this file in the same
commit: a new secret, a new platform, a new install route, a new registry
asset.
