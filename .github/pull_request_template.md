## What and why

<!-- What changes, and what problem it solves. Link the issue if there is one. -->

## How it was tested

<!-- Unit tests, a local image, a test send against ELSTER with a Testmerker, … -->

- [ ] `go test ./...`, `golangci-lint run` and `go generate ./...` (no diff) pass
- [ ] Users notice this change, and it has an entry under `releases/next/` (or the description says what they notice)
- [ ] Targets the right branch: the current major version (`N.x`) unless it breaks something, then `main`
- [ ] Deprecates or breaks something, and has an entry under `upgrading/` (see VERSIONING.md)
