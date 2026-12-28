# Releasing

> **Content type**: Task — how to publish a release.
> **Audience**: Maintainers
> **Verified**: 2026-12-28 — matches `scripts/release.sh`

## Purpose

Publish a new version of GoFLE. What the script builds and publishes is described in
[Release Process](../release/release-process.md).

---

## Prerequisites

- A Linux computer with Docker
- GoReleaser v2: `go install github.com/goreleaser/goreleaser/v2@latest`
- A GitHub token with the `repo` scope. The script asks for it if `GITHUB_TOKEN` is not set

---

## Prepare

1. Run all [checks](testing.md#other-checks) and tests.
2. In `CHANGELOG.md`, rename `[Unreleased]` to the new version with the date. Update
   `docs/en/release/changelog.md` and `docs/uk/release/changelog.md`.
3. Commit. The script asks for confirmation if the working tree is not clean.

---

## Test the Packages

```bash
./scripts/release.sh v2.3.0 --snapshot
```

This builds everything into `dist/` and does not publish. It does create the local tag if
the tag does not exist yet; delete it if you will make more commits:
`git tag -d v2.3.0`.

---

## Publish

```bash
./scripts/release.sh v2.3.0
```

| Flag | Description |
|------|-------------|
| `--snapshot` | Build and package only |
| `--skip-build` | Use the desktop app already built in `dist/` |
| `--no-publish` | Build, package and push the tag, but do not create the release |

---

## After the Release

1. Open the [release page](https://github.com/FanSoftLab/gofle/releases) and download the
   files.
2. Check the sums: `sha256sum -c checksums.txt --ignore-missing`.
3. Start the desktop app, open a file and run a search. Run `gofle_cli version`.

---

## Roll Back

Deleting a release breaks the links of those who already use it. If you can, publish a fixed
version instead.

```bash
gh release delete v2.3.0 --yes
git push origin :refs/tags/v2.3.0
git tag -d v2.3.0
```

---

## Related Information

- [Release Process](../release/release-process.md)
- [Changelog](../release/changelog.md)
- [Build with Docker](../getting-started/install-docker.md)
