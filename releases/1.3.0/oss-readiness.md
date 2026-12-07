---
bump: minor — releases gain provenance attestations and SBOMs
covers: |
  73834b2 Lint with golangci-lint in CI
  43dd84f Attest releases and take their notes from CHANGELOG.md
  6dd6b5f Add contributor, security and release documentation
area: security
---
# oss-readiness

Signed build provenance and SBOMs for every release, a plain MIT LICENSE with ERiC's note in NOTICE, and the
documents an open source project needs.

## Pre-release

- [x] The first release under the process: `CHANGELOG.md` gets its section from this release's notes, otherwise
      the release workflow stops in its first job.

## Sequencing & timing

## After the release — required

## Verification

- [x] `gh attestation verify oci://ghcr.io/siemendev/eric-rest:<version> --repo siemendev/eric-rest` passes.
- [x] `gh attestation verify` passes for a downloaded tarball.
- [x] `docker buildx imagetools inspect ghcr.io/siemendev/eric-rest:<version> --format '{{ json .SBOM }}'` shows an
      SBOM for both platforms.
- [x] The GitHub release text starts with the changelog section.
- [x] Every bundle and image contains `NOTICE`.

## Backfills & migrations

## Cleanup & risks

- The attestation and changelog steps run for the first time in this release; a failure there comes after the
  images are pushed. Fix forward with a patch release.

## Users notice

### Headline

- **Verifiable releases.** Every image and release file now carries a build provenance attestation, and images an
  SBOM. `gh attestation verify` proves a file or image was built by this repository's release workflow; see
  Verifying a release in SECURITY.md.

### Need to know

### Also shipped

- Release notes now live in `CHANGELOG.md` and open every GitHub release.
- Bundles and images contain `NOTICE`, which says that ERiC is under its own licence; `LICENSE` is plain MIT.
- Security reports go through GitHub's private vulnerability reporting (SECURITY.md).

### Fixed

- On shutdown eric-rest waits for running requests before it closes ERiC.
