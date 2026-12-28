# Release Process

> **Content type**: Reference — how releases are built and what they contain.
> **Audience**: Maintainers, contributors
> **Verified**: 2026-12-28 — matches `scripts/release.sh` and `.goreleaser.yaml`

## Purpose

Describe the parts of the release process. The steps for a maintainer are in
[Releasing](../contributing/releasing.md).

---

## Principles

- A release is made on a local computer. There is no release job in CI.
- `build.sh` builds the desktop app in Docker, because it needs CGO and Wails.
- GoReleaser builds the CLI, packages it and creates the GitHub release.
- The desktop app is released for Linux and Windows on x86-64. It cannot be cross-compiled
  for ARM64 or macOS; build it there from source.

---

## What `release.sh` Does

1. Checks that the third-party license texts are up to date.
2. Creates the git tag, if it does not exist.
3. Builds the desktop app for Linux and Windows with `build.sh`.
4. Copies the desktop binaries and the license texts to `.goreleaser/staging/`.
5. Pushes the tag and runs `goreleaser release --clean`.

---

## Published Files

| File | Contents |
|----------|-------------|
| `gofle-linux-amd64` | Desktop app for Linux x86-64 |
| `gofle-windows-amd64.exe` | Desktop app for Windows x86-64 |
| `gofle_<version>_Linux_x86_64.tar.gz` | CLI for Linux x86-64 |
| `gofle_<version>_Linux_arm64.tar.gz` | CLI for Linux ARM64 |
| `gofle_<version>_Windows_x86_64.zip` | CLI for Windows x86-64 |
| `gofle_<version>_Windows_arm64.zip` | CLI for Windows ARM64 |
| `gofle-third-party-licenses.txt` | License texts of GoFLE and everything in it |
| `checksums.txt` | SHA-256 sums of all files |

Every CLI archive contains `gofle_cli`, `LICENSE.md`, `LICENSES.md`, `README.md`,
`CHANGELOG.md` and `third-party-licenses.txt`.

---

## Version

The version, commit and build date are set with `-ldflags` in `GoFLE/pkg/version`. You can see
them with `gofle_cli version`; the desktop app shows the version in **Help**.

---

## Release Notes

GoReleaser makes the notes of the GitHub release from the commits. It leaves out merges and
commits that start with `docs:`, `test:`, `chore:` or `ci:`. `CHANGELOG.md` is written by
hand.

---

## Related Information

- [Releasing](../contributing/releasing.md)
- [Changelog](changelog.md)
- [Build Script Flags](../getting-started/install-docker.md#build-script-flags)
