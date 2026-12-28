# Coding Conventions

> **Content type**: Reference — code style for Go and TypeScript.
> **Audience**: Contributors
> **Verified**: 2026-12-28 — matches `.golangci.yml` and `frontend/tsconfig.json`

## Purpose

Describe the rules that the code of GoFLE follows.

---

## Go

### Format and Names

- Format the code with `gofmt`. There is no line length limit.
- Name an error type with the `Error` suffix (`HostKeyUnknownError`) and an error variable
  with the `Err` prefix (`ErrTabNotFound`).

### Comments

Start the comment of an exported name with that name. Explain why the code is written this
way when it is not clear from the code itself.

### Errors

- Wrap an error with context: `fmt.Errorf("open index: %w", err)`.
- Compare errors with `errors.Is` and `errors.As`, not by their text.
- Do not write passwords and keys to the log or to an error text.

### Concurrency

- `App` and each tab have their own mutex. Do not hold a tab lock during a long operation,
  such as an export or a network call: copy what you need, then unlock.
- Pass `context.Context` to operations that can be canceled.

### Package Rules

- `pkg/ssh` and `pkg/ftp` implement the interfaces of `pkg/remote` and do not import each
  other.
- `pkg/indexer` uses only the standard library.
- The backend never sends stored passwords to the frontend.

---

## Linters

The settings are in `.golangci.yml` (golangci-lint 2.x). The file lists every enabled linter
and explains which ones are left out and why.

```bash
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

golangci-lint config verify   # check .golangci.yml
golangci-lint run             # report (also: make lint)
golangci-lint run --fix       # fix what can be fixed (also: make lint-fix)
```

A `//nolint` comment must name the linter and give the reason:
`//nolint:errorlint // compared directly on purpose`.

---

## TypeScript

- The code is checked in `strict` mode: `npx tsc --noEmit`.
- There is no UI framework. Modules share state through `AppContext`.
- Use the generated types from `frontend/src/wailsjs/go/models.ts` for backend data.
- Escape every text from a log or a server before you put it into HTML.

### Interface Texts

Add each text to both `frontend/src/i18n/en.json` and `uk.json`, and use the terms of the
[glossary](../../glossary.md). In HTML, use `data-i18n="key"`; in code, use `t('key')`.

---

## Documentation

- When the behavior changes, update the page in both `docs/en` and `docs/uk`.
- Add a user-visible change to the `[Unreleased]` section of `CHANGELOG.md`.

---

## Related Information

- [Development Setup](dev-setup.md)
- [Testing](testing.md)
- [PR Workflow](pr-workflow.md)
