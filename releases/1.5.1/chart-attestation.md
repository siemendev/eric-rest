---
bump: patch — a fix to the release workflow; nothing in the service, images or chart changes
covers: |
  ea2e861 Log in to ghcr.io with Docker before attesting the chart
area: packages
---
# chart-attestation

The release workflow attests the Helm chart again: 1.5.0 pushed its chart, then stopped at the attestation, so it
has no GitHub release.

## Pre-release

Checked, nothing needed: no companion change.

## Sequencing & timing

Checked, nothing needed.

## After the release — required

Checked, nothing needed: the chart package on ghcr.io is already public (anonymous `helm show chart` of 1.5.0
works).

## Verification

- [x] The release workflow's `chart` job is green, and
  `gh attestation verify oci://ghcr.io/siemendev/charts/eric-rest:X.Y.Z --repo siemendev/eric-rest` passes. — run 47824474751 green; attestation verify exits 0.
- [x] `gh release view vX.Y.Z` exists and its text starts with the changelog section. — latest, 10 assets, text starts with the 1.5.1 section.

## Backfills & migrations

Checked, nothing needed: no backfill. 1.5.0's images and chart stay published without a GitHub release and without a
chart attestation; tags are never moved.

## Cleanup & risks

Checked, nothing needed.

## Users notice

### Headline

### Need to know

### Also shipped

### Fixed

- 1.5.0 has no GitHub release and its chart no attestation; 1.5.1 is the same release with both. Use 1.5.1.
