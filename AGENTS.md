# eric-rest agent instructions

- Never attribute commits, pull requests or releases to a coding agent: no `Co-Authored-By` trailers, no
  "Generated with" lines, no agent names in messages. Commits are authored by the person who directs the work.
- This repository is public. Commit messages and texts make sense to an outside contributor: no internal links,
  ticket codes, customer names or references to other projects.
- ERiC is never committed, not even its headers, documentation or samples. The build downloads it.
- `go test ./...` and `go generate ./...` (no diff) before a commit; the `Dockerfile` is the single place for the
  ERiC version.
