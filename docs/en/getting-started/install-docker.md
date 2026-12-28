# Build with Docker

> **Content type**: Task — build GoFLE using the provided Docker image.
> **Audience**: All users
> **Prerequisites**: [Prerequisites](prerequisites.md) — Docker 20.10+, BuildKit enabled
> **Verified**: 2026-10-29 — tested on Linux, macOS, Windows (WSL2)

## Purpose

Build a production GoFLE binary using the reproducible Docker build. This is the recommended method for releases and for users without a local Go/Node.js toolchain.

## Prerequisites

- Docker 20.10+ with BuildKit enabled (`DOCKER_BUILDKIT=1`)
- Git (to clone repository)
- No Go, Node.js, or system libraries required on host

## Procedure

1. Clone the repository:
   ```bash
   git clone https://github.com/FanSoftLab/gofle.git
   cd gofle
   ```

2. Build the native Linux binary (default):
   ```bash
   ./build.sh
   ```
   The desktop app `gofle` and the terminal viewer `gofle_cli` appear in `./dist/`.

3. (Optional) Build for multiple platforms:
   ```bash
   ./build.sh -os all -arch all
   ```
   Artifacts appear in `./dist/`.

4. (Optional) Run tests before building:
   ```bash
   ./build.sh -run-tests
   ```

5. (Optional) Build development binary:
   ```bash
   ./build.sh -mode dev
   ```

## Build Script Flags

| Flag | Values | Default | Description |
|------|--------|---------|-------------|
| `-mode` | `dev` \| `prod` | `prod` | Build mode |
| `-os` | `linux` \| `mac` \| `windows` \| `all` | `linux` | Target operating system |
| `-arch` | `amd64` \| `arm64` \| `all` | `amd64` | Target architecture |
| `-run-tests` | (flag) | off | Run `go test ./...` and `go vet` before building |
| `-target` | `gui` \| `cli` \| `all` | `all` | Desktop app, terminal viewer or both |
| `-v` | version string | from git | Version to embed in the binaries |
| `-cli-name` | file name | `gofle_cli` | Name of the CLI binary |
| `-no-cache` | (flag) | off | Ignore the Docker cache |
| `-h` | — | — | Show help |

## Expected Result

- Binaries and `checksums.txt` in `./dist/`
- Binary includes embedded frontend assets
- The desktop app needs only WebKitGTK 4.1 (Linux) or WebView2 (Windows); `gofle_cli` needs nothing

## Verification

```bash
# Check the version
./dist/gofle_cli version

# Start the desktop app
./dist/gofle
```

## Troubleshooting

| Symptom | Cause | Resolution |
|---------|-------|------------|
| `docker: command not found` | Docker not installed | Install Docker from [docker.com](https://docker.com) |
| `permission denied` | User not in docker group | Run `sudo usermod -aG docker $USER` and re-login |
| `buildx failed` | BuildKit not enabled | Export `DOCKER_BUILDKIT=1` or run `docker buildx create --use` |
| A desktop app target is skipped | It cannot be cross-compiled | From Linux only `linux/amd64` and `windows/amd64` are built. Build the others on the target system |

## Related Information

- [Local Build](install-local.md)
- [Linux Package Install](install-linux.md)
- [First Run](first-run.md)
- [Release Process](../release/release-process.md)