# eric-rest agent instructions

- Never attribute commits, pull requests or releases to a coding agent: no `Co-Authored-By` trailers, no
  "Generated with" lines, no agent names in messages. Commits are authored by the person who directs the work.
- This repository is public. Commit messages and texts make sense to an outside contributor: no internal links,
  ticket codes, customer names or references to other projects.
- ERiC is never committed, not even its headers, documentation or samples. The build downloads it.
- Work happens on feature branches and lands on `main` through pull requests; only release bookkeeping is pushed
  to `main` directly (see [`RELEASING.md`](RELEASING.md)).
- `go test ./...`, `golangci-lint run` and `go generate ./...` (no diff) before a commit; the `Dockerfile` is the
  single place for the ERiC version.

## Finishing a change: debrief, then ask about a release

When you finish something real — a feature, a fix, a behaviour change — run **`/debrief`** before
handing off, even when shipping it needs nothing: it writes one file for your change into the
releases directory with what the release has to *do* and what users *notice*, and only you can still
say either. On a feature branch, debrief before the merge request is merged — the file belongs in
it. The only session that debriefs nothing is one nobody outside the repo would notice: dependency
bumps, refactors, tests, internal docs.

Once the change is on the main branch, **ask whether to release** (`/release`). Never start a
release unasked. How this project ships, what a release may do on production without asking, and
where announcements go is in [`RELEASING.md`](RELEASING.md).
