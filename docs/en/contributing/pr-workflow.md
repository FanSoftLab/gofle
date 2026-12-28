# Pull Request Workflow

> **Content type**: Task — from a fork to a merged change.
> **Audience**: Contributors
> **Verified**: 2026-12-28

## Purpose

Describe how to send a change to GoFLE.

---

## Before You Start

- Look for an [existing issue](https://github.com/FanSoftLab/gofle/issues).
- For a large change, open an issue first and agree on the approach.
- Put one logical change in one pull request.

---

## Steps

### 1. Create a Branch

```bash
git clone https://github.com/YOUR_USERNAME/gofle.git
cd gofle
git remote add upstream https://github.com/FanSoftLab/gofle.git
git checkout -b fix/ssh-timeout
```

Start the branch name with the type of the change: `feat/`, `fix/`, `refactor/`, `docs/` or
`chore/`.

### 2. Make the Change

Add a test for new behavior. For a user-visible change, update `CHANGELOG.md` and the pages in
`docs/en` and `docs/uk`.

### 3. Check It

```bash
go vet ./... && go test ./... && golangci-lint run
cd frontend && npx tsc --noEmit && npm test
```

The repository has no CI configuration, so run these commands before every push.

### 4. Commit

Use [Conventional Commits](https://www.conventionalcommits.org/):

```
fix(ssh): stop the tail when the host key changes

The reconnect loop kept trying with the old key.
```

The first line says what the commit does, in at most 72 characters. The text below says why.

### 5. Open the Pull Request

Push the branch and open a pull request to `main`. Describe what changed, why, and how you
tested it. Add a screenshot for a change in the interface.

---

## Breaking Changes

Discuss a breaking change in an issue first. Describe what the user must do in
[Migration Guides](../release/migration-guides.md).

---

## Related Information

- [Development Setup](dev-setup.md)
- [Coding Conventions](coding-conventions.md)
- [Testing](testing.md)
