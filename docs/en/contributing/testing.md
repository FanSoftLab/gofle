# Testing Guide

> **Content type**: Reference — how to run and write tests.
> **Audience**: Contributors
> **Verified**: 2026-12-28

## Purpose

Describe the tests of the Go backend and the TypeScript frontend.

---

## Go Tests

The tests use only the standard `testing` package. They are in `*_test.go` files next to the
code.

```bash
# All tests; frontend/dist must exist
go test ./...

# With the race detector, slower
go test -race ./...

# One package or one test
go test ./pkg/search
go test ./pkg/search -run TestName -v

# Benchmarks
go test -run '^$' -bench=. ./pkg/search
```

- Use a table of cases when a function has many inputs.
- Create files in `t.TempDir()`, so that a test never touches the real config directory.
- Test SSH and FTP code against a server started inside the test, not against a real host.
- Example functions (`ssh_example_test.go`) are also run and checked.

---

## Frontend Tests

The tests use Vitest with jsdom. They are in `frontend/test/`.

```bash
cd frontend
npm test                                    # all tests
npx vitest run test/search_advanced.test.ts # one file
npx vitest                                  # run again after each change
npx tsc --noEmit                            # type check
```

---

## Tests with a Real Server

Two programs open a log on a real server and print what they receive. Use them before a
release or after a change in `pkg/ssh` or `pkg/ftp`. Pass `-h` to see the flags.

```bash
go run ./scripts/ssh-live-integration -h
go run ./scripts/ftp-live-integration -h
```

---

## Other Checks

```bash
go vet ./...
golangci-lint run
govulncheck ./...
scripts/collect-licenses.sh --check
```

The linter is described in [Coding Conventions](coding-conventions.md#linters). Install
`govulncheck` with `go install golang.org/x/vuln/cmd/govulncheck@latest`.

---

## Related Information

- [Development Setup](dev-setup.md)
- [Coding Conventions](coding-conventions.md)
- [PR Workflow](pr-workflow.md)
