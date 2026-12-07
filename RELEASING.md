# Releasing eric-rest

The project facts the `debrief`, `release`, `follow-up` and `announce` skills work from
([release-process](https://github.com/siemendev/release-process)). The skills carry the process; this file carries
everything that is specific to this project. Keep the section headings — the skills look them up by name.

## Files

- **Releases:** `releases/`.
  - `releases/next/` — one file per debriefed change, `<theme>.md`, waiting for the next release.
  - `releases/<version>/` — one directory per release, named by its version without `v` (`releases/1.3.0/`):
    `RELEASE.md` (frontmatter `status: in-flight | open | closed`, `announced: no | <announcement name> | n/a`,
    the outcome) plus the theme files it shipped. Releases up to 1.2.0 predate the process and have no directory.
- **Announcement archive:** `releases/announcements/` — one file per post: the text exactly as posted, the first
  draft, and what moved between them.

## Versioning

Semver tags `vX.Y.Z` on origin. The release is named `X.Y.Z` (directory, changelog, `RELEASE.md`); the tag is
`v` + that name. Read the last release with
`git ls-remote --tags origin | sed 's#.*refs/tags/##' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1`.

A new ERiC version is at least a minor bump. A change that removes an endpoint or field, or moves forms out of a
package, is a major bump; moving `ERIC_FROM_YEAR` on is not, the `-slim` variants are documented to keep only the
current tax years.

## Pushing bookkeeping

`main` is protected: changes land through pull requests with green CI. Repository admins may bypass the rule, and
release bookkeeping uses that: the cut commit, ticks, closing and announcement archives are committed straight to
`main` and pushed right away by whoever runs the release (a repository admin). A push to `main` deploys nothing;
only a `v*` tag releases. Debriefs travel with their feature branch's pull request.

## Shipping procedure

### Preflight

- `gh auth status` shows an account with admin rights on `siemendev/eric-rest` (bypass for the cut commit, push for
  the tag).
- The working tree is on `main`, clean, and equal to `origin/main` (`git fetch && git status`).
- CI on `origin/main` is green: `gh run list --workflow ci --branch main --limit 1`.
- `CHANGELOG.md` carries the section `## X.Y.Z (YYYY-MM-DD)` written in step 5a; the release workflow fails before
  it builds anything if the section is missing.

### Deliver the cut

1. Push the cut commit to `main` (admin bypass): `git push origin main`.
2. Tag exactly the cut commit and push the tag:
   `git tag -a vX.Y.Z -m vX.Y.Z <cut commit> && git push origin vX.Y.Z`.
3. Watch the release workflow until it ends: `gh run watch $(gh run list --workflow release --limit 1 --json databaseId -q '.[0].databaseId') --exit-status`.
   It runs the tests and the changelog check, builds a tarball and a multi-arch image per package and variant (with and without `-slim`), attests them,
   starts every image on amd64 and arm64, and publishes the GitHub release. A failed job is the gate: report it,
   fix it in a new pull request, and release the fix as the next patch version — never move or delete the tag.

### Confirm live

- `gh release view vX.Y.Z` exists, is marked latest, has 8 tarballs, the `.bin` and `SHA256SUMS`, and its text
  starts with the changelog section.
- `docker buildx imagetools inspect ghcr.io/siemendev/eric-rest:X.Y.Z` lists `linux/amd64` and `linux/arm64`, and
  `ghcr.io/siemendev/eric-rest:latest` has the same digest; `:X.Y.Z-slim` and `:slim` share one too.
- `gh attestation verify oci://ghcr.io/siemendev/eric-rest:X.Y.Z --repo siemendev/eric-rest` passes.

### Rollback notes

Published tags, releases and images are never deleted or moved: people pin them. A broken release is followed by a
fixed patch release. If a release must not be used at all, mark the GitHub release as pre-release (so it is no
longer latest) and say why in its text; re-tag `latest` only by publishing the next release.

### Cut rules

- The release notes are the new section at the top of `CHANGELOG.md`, committed in the cut commit (see Release
  notes).
- Moving to a new ERiC version (the `ERIC_*` arguments at the top of the `Dockerfile`) is a change of its own, with
  its own pull request and debrief, never something the release does.

## Autonomy on production

"Production" is what a release publishes: the GitHub release, the images on `ghcr.io/siemendev/eric-rest` and the
tarballs. eric-rest runs nowhere on our side; people run it themselves.

**Allowed without asking:**

- Reading everything: releases, workflow runs and logs, images, attestations, issues and pull requests.
- Pulling any published image or tarball and running it locally or on a CI runner with the test manufacturer ID
  `74931`: `GET /healthz`, `/version`, `/openapi.yaml`, the helper endpoints (`/identifiers/check`,
  `/tax-numbers/convert`, `/states…`, `/test-tax-offices`, `/tax-offices/…`, `/data-types/…/selection-lists` and
  their deprecated 1.0 routes), `POST /data-sets/validate`, `POST /data-sets/print` and `POST /process` without
  `send`.
- Pushing release bookkeeping to `main` and the release tag, as described above.
- Editing the text of the GitHub release this session published, to fix a mistake in it.
- Commenting on issues the release fixed and closing them.

**Never without the user:**

- Sending anything to ELSTER (`POST /data-sets/send`, `POST /process` with `send`), even with a Testmerker.
- Deleting or moving a tag, a release or an image tag; marking a release as pre-release.
- Changing repository settings, branch rules or secrets.

**Observe instead of provoking:** the first real report from a user of a new release (an issue, a discussion)
— write a verification that depends on real use as a `[watch]`.

## Test surfaces

- **Local Docker:** `docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=74931 ghcr.io/siemendev/eric-rest:X.Y.Z`.
  Probe: `docker info` answers. If not, the user starts Docker.
- **GitHub:** probe `gh api repos/siemendev/eric-rest --jq .permissions.admin` prints `true`. If not, the user runs
  `gh auth login` with the account that owns the repository.
- **CI runners:** the release workflow's smoke jobs start every image on amd64 and arm64; their result counts as
  the verification that the images start.

There is no test certificate yet; a test send against ELSTER is not part of any verification until one exists and
this section says so.

## Debrief rules

- **`Users notice` language:** English
- **Areas:** `api` (endpoints and their answers), `packages` (images, tarballs, which forms they carry), `eric`
  (the bundled ERiC version), `operations` (options, logs, running it), `security`.
- **Not a Headline here:** dependency bumps, CI changes, refactors.

Additions for this project:

- A change to `api/openapi.yaml` says in `Users notice` which endpoints or fields changed; a removed or renamed one
  is `breaking` and claims a major bump.
- A new ERiC version names the ERiC version and what it brings (new forms, the new minimum version) and claims at
  least a minor bump.
- Changes to which forms a package carries, or which tax years its `-slim` variant keeps, list the forms moved.

## Release notes

- **Where:** `CHANGELOG.md` in the repository root, one section per release, newest first, headed
  `## X.Y.Z (YYYY-MM-DD)`. The release workflow puts that section at the top of the GitHub release text, followed by
  the image list and GitHub's generated list of pull requests.
- **URL:** <https://github.com/siemendev/eric-rest/blob/main/CHANGELOG.md> and
  `https://github.com/siemendev/eric-rest/releases/tag/vX.Y.Z`
- **Languages:** English
- **Review:** ask
- **Page shape:** a section, not a page: the TL;DR as a plain paragraph under the heading, then `### Action needed`,
  `### The big things`, `### Good to know` and `### Fixed` as needed; empty ones are left out.
- **Build:** none.

## Announcements

None yet. `/announce` has no channel; releases are marked `announced: n/a`. Add a platform and channel here to
start.
