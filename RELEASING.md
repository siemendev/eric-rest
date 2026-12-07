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
- **Upgrade entries:** `upgrading/<major>.0/<theme>.md`, one per breaking change of the next major version, and
  `UPGRADING-v<major>.md` in the root, written from them when that major version is cut (see
  [VERSIONING.md](VERSIONING.md)).
- **Announcement archive:** `releases/announcements/` — one file per post: the text exactly as posted, the first
  draft, and what moved between them.

## Versioning

Semver tags `vX.Y.Z` on origin. The release is named `X.Y.Z` (directory, changelog, `RELEASE.md`); the tag is
`v` + that name. What is compatible, the branches and how a major version is prepared are in
[VERSIONING.md](VERSIONING.md).

**Branches.** Every major version releases from its own branch: `N.y.z` from `N.x`, and only `(N+1).0.0` from
`main`. Where the skills say *the main branch*, read the branch the release comes from. Find it before anything
else: a release from `N.x` is a minor or patch release of major version N; a release from `main` is the next major
version.

**The last release** is the last one of the branch's major version (`N=1` for `1.x`); for `main` the last release
of all:
`git ls-remote --tags origin | sed 's#.*refs/tags/##' | grep -E "^v${N}\.[0-9]+\.[0-9]+$" | sort -V | tail -1`
(`'^v[0-9]+\.[0-9]+\.[0-9]+$'` for `main`).

**Bumps.** A `major` claim on `N.x` is a violation: the change breaks something and belongs on `main`, behind a
deprecation on `N.x` (VERSIONING.md). A release from `main` is always `(N+1).0.0`, whatever the claims say.

A new ERiC version is at least a minor bump. A change that removes an endpoint or field, or moves forms out of a
package, is a major bump; moving `ERIC_FROM_YEAR` on is not, the `-slim` variants are documented to keep only the
current tax years.

## Pushing bookkeeping

`main` and the `N.x` branches are protected: changes land through pull requests with green CI. Repository admins
may bypass the rule, and release bookkeeping uses that: the cut commit, ticks, closing and announcement archives
are committed straight to the branch the release comes from and pushed right away by whoever runs the release (a
repository admin). Bookkeeping on an `N.x` branch is then merged up to `main` (VERSIONING.md, Merge up) through a
pull request. A push to a branch deploys nothing; only a `v*` tag releases. Debriefs and upgrade entries travel
with their feature branch's pull request.

## Shipping procedure

### Preflight

- `gh auth status` shows an account with admin rights on `siemendev/eric-rest` (bypass for the cut commit, push for
  the tag).
- The working tree is on the branch the release comes from (`N.x`, or `main` for a major version), clean, and
  equal to its origin (`git fetch && git status`).
- CI on that branch is green: `gh run list --workflow ci --branch <branch> --limit 1`.
- A major version from `main`: the steps of Releasing a major version in VERSIONING.md are done — `N.x` has
  nothing waiting and is merged up, no upgrade entry is still `deprecated`, and `UPGRADING-v<major>.md` is in the
  cut.
- `CHANGELOG.md` carries the section `## X.Y.Z (YYYY-MM-DD)` written in step 5a; the release workflow fails before
  it builds anything if the section is missing.

### Deliver the cut

1. Push the cut commit to its branch (admin bypass): `git push origin <branch>`.
2. Tag exactly the cut commit and push the tag:
   `git tag -a vX.Y.Z -m vX.Y.Z <cut commit> && git push origin vX.Y.Z`.
3. Watch the release workflow until it ends: `gh run watch $(gh run list --workflow release --limit 1 --json databaseId -q '.[0].databaseId') --exit-status`.
   It runs the tests and the changelog check, builds a tarball and a multi-arch image per package and variant (with and without `-slim`), attests them,
   starts every image on amd64 and arm64, pushes the Helm chart with the release's version, attests it, and publishes
   the GitHub release. A failed job is the gate: report it,
   fix it in a new pull request, and release the fix as the next patch version — never move or delete the tag.
4. A release from `N.x`: open the merge-up pull request to the next branch up, as far as `main`.
5. A major version: create `<major>.x` from the tag and push it
   (`git push origin v<major>.0.0^{commit}:refs/heads/<major>.x`). Its branch rule and making it the default
   branch are repository settings: ask the user.

### Confirm live

- `gh release view vX.Y.Z` exists, is marked latest when it is the highest version released (a release of an
  older major version is not), has 8 tarballs, the `.bin` and `SHA256SUMS`, and its text
  starts with the changelog section.
- `docker buildx imagetools inspect ghcr.io/siemendev/eric-rest:X.Y.Z` lists `linux/amd64` and `linux/arm64`, and
  `:X` has the same digest; so does `:latest` when this is the highest version released. `:X.Y.Z-slim` and `:X-slim`
  share one too, and `:slim` when it is the highest.
- `gh attestation verify oci://ghcr.io/siemendev/eric-rest:X.Y.Z --repo siemendev/eric-rest` passes.
- `helm show chart oci://ghcr.io/siemendev/charts/eric-rest --version X.Y.Z` shows `appVersion: X.Y.Z`, without
  logging in to ghcr.io, and `gh attestation verify oci://ghcr.io/siemendev/charts/eric-rest:X.Y.Z --repo siemendev/eric-rest`
  passes.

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

"Production" is what a release publishes: the GitHub release, the images on `ghcr.io/siemendev/eric-rest`, the
Helm chart on `ghcr.io/siemendev/charts/eric-rest` and the tarballs. eric-rest runs nowhere on our side; people run it themselves.

**Allowed without asking:**

- Reading everything: releases, workflow runs and logs, images, attestations, issues and pull requests.
- Pulling any published image or tarball and running it locally or on a CI runner with the operator's manufacturer
  ID (see Test surfaces): `GET /healthz`, `/version`, `/openapi.yaml`, the helper endpoints (`/identifiers/check`,
  `/tax-numbers/convert`, `/states…`, `/test-tax-offices`, `/tax-offices/…`, `/data-types/…/selection-lists` and
  their deprecated 1.0 routes), `POST /data-sets/validate`, `POST /data-sets/print` and `POST /process` without
  `send`. The test manufacturer ID `74931` is enough to start an image and for the helpers; ERiC refuses it for
  every data set.
- Test sends to ELSTER: data sets with a `Testmerker`, signed with ERiC's test certificate, through the e2e suite
  (`go test -tags e2e ./e2e`) or the `e2e` workflow. ELSTER treats them as test cases.
- Pushing release bookkeeping to `main` and the release tag, as described above.
- Editing the text of the GitHub release this session published, to fix a mistake in it.
- Commenting on issues the release fixed and closing them.

**Never without the user:**

- Sending a data set without a `Testmerker` (`live: true`), or with a certificate other than ERiC's test
  certificate.
- Deleting or moving a tag, a release or an image tag; marking a release as pre-release.
- Changing repository settings, branch rules or secrets.

**Observe instead of provoking:** the first real report from a user of a new release (an issue, a discussion)
— write a verification that depends on real use as a `[watch]`.

## Test surfaces

- **Local Docker:** `docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=$ERIC_E2E_MANUFACTURER_ID ghcr.io/siemendev/eric-rest:X.Y.Z`.
  Probe: `docker info` answers. If not, the user starts Docker.
- **The operator's manufacturer ID:** not in the repository; it is the repository secret `ERIC_MANUFACTURER_ID`,
  which no one can read back. Probe: `ERIC_E2E_MANUFACTURER_ID` is set in the environment. If not, ask the user for
  it; without it, data set checks run only through the `e2e` workflow.
- **ERiC's test certificate:** `docker buildx build --target testdata --output type=local,dest=e2e/testdata .`
  exports it from the pinned ERiC download (PIN `123456`); it is never committed.
- **End-to-end suite:** against a running image,
  `ERIC_E2E_URL=http://localhost:8080 ERIC_E2E_MANUFACTURER_ID=… go test -tags e2e -count=1 -v ./e2e` runs every
  endpoint, a real UStVA validation and print, and a test send to ELSTER (`TestSend`). `TestLStA` needs the
  `company` package or larger; against a smaller one it skips.
- **`e2e` workflow:** `gh workflow run e2e --ref vX.Y.Z` builds the tag and runs the suite with the secret, the
  test send included; no local manufacturer ID needed. It also runs on every push to `main` and `*.x` and weekly.
- **GitHub:** probe `gh api repos/siemendev/eric-rest --jq .permissions.admin` prints `true`. If not, the user runs
  `gh auth login` with the account that owns the repository.
- **CI runners:** the release workflow's smoke jobs start every image on amd64 and arm64; their result counts as
  the verification that the images start.

## Debrief rules

- **`Users notice` language:** English
- **Areas:** `api` (endpoints and their answers), `packages` (images, tarballs, which forms they carry), `eric`
  (the bundled ERiC version), `operations` (options, logs, running it), `security`.
- **Not a Headline here:** dependency bumps, CI changes, refactors.

Additions for this project:

- On `N.x` nothing claims `major`. A deprecation is a `Need to know` marked `action`: what is deprecated, what
  to use instead, and that it goes in the next major version. Its pull request adds the upgrade entry.
- On `main`, a removal or other break is a `Need to know` marked `breaking` that points to `UPGRADING-v<major>.md`,
  and its pull request adds or updates the upgrade entry.

- A change to `api/openapi.yaml` says in `Users notice` which endpoints or fields changed; a removed or renamed one
  is `breaking`, claims a major bump and can only land on `main`.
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
- **Page shape:** a section, not a page, in the categories of [Keep a Changelog](https://keepachangelog.com/):
  the TL;DR as a plain paragraph under the heading, then `### Upgrading`, `### Added`, `### Changed`,
  `### Deprecated`, `### Removed`, `### Fixed` and `### Security` as needed; empty ones are left out. The debrief
  headings (Headline, Need to know, Also shipped) only set the order and weight within a category, never a heading
  of their own: Headlines come first, as a short paragraph led by a bold name; everything else is one bullet.
  - `Upgrading` holds only what a user has to do with this release to keep their setup working.
  - Something to move away from before the next major version goes under `Deprecated`, with what to use instead.
  - `Security` is for fixed vulnerabilities; a security feature is `Added`.
  - A major version's `### Upgrading` links its `UPGRADING-v<major>.md`.
- **Build:** none.

## Announcements

None yet. `/announce` has no channel; releases are marked `announced: n/a`. Add a platform and channel here to
start.
