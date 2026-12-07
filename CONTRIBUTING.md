# Contributing

Issues and pull requests are welcome. For anything bigger than a fix, open an issue first so we can agree on the
approach before you spend time on it.

## Before you start

- **ERiC is never committed**, not its libraries, headers, documentation or samples.
  The build downloads ERiC from the tax administration and checks it against the SHA-256 pinned in the
  [`Dockerfile`](Dockerfile), the single place for the ERiC version.
- The unit tests run against a fake ERiC. The end-to-end tests in [`e2e/`](e2e) run against the real ERiC and
  send test cases to ELSTER, which needs your own manufacturer ID; ERiC's sample ID `74931` is blocked for sending.
- Security problems go through [SECURITY.md](SECURITY.md), not an issue.

## Development

You need Go (the version in [`go.mod`](go.mod)) and Docker with buildx.

```bash
go test ./...
go generate ./...       # after changing api/openapi.yaml; commit the result
golangci-lint run       # configuration in .golangci.yml
docker buildx build -t eric-rest .
docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=74931 eric-rest
ERIC_E2E_MANUFACTURER_ID=12345 e2e/run.sh   # builds the image and runs the end-to-end tests against it
```

The API is contract first: change [`api/openapi.yaml`](api/openapi.yaml), run `go generate ./...`, then implement
the generated interface in `internal/server`. ERiC's C functions are bound in `internal/eric` with purego, no cgo.

## Pull requests

- One topic per pull request, branched from the lowest branch it belongs on: a fix to the oldest maintained major
  version that has the bug, a feature to the current major version (`1.x`), a breaking change to `main`, the next
  major version. Branches only change through pull requests. [VERSIONING.md](VERSIONING.md) has the details.
- Within a major version nothing breaks. A change that would break something adds the new way next to the old one
  and deprecates the old one; removing it is a separate pull request to `main` (VERSIONING.md, Building a change
  across two major versions). Either one adds an entry under `upgrading/`.
- CI runs the tests, the linter, the check that generated code is current, and builds the image and starts ERiC in
  it. All of it has to be green. The `e2e` workflow runs the end-to-end tests where the repository secret
  `ERIC_MANUFACTURER_ID` is set, and weekly, to notice when ELSTER changes something.
- Write commit messages that explain what changed and why, in plain English. They end up in the release notes.
- Changes users notice get an entry under `releases/next/`; see [RELEASING.md](RELEASING.md). The maintainer can
  write it for you if you describe the change in the pull request.

By contributing you agree that your contribution is licensed under the [MIT licence](LICENSE) of this project, and
to follow the [code of conduct](CODE_OF_CONDUCT.md).
