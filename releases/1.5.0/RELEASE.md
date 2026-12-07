---
status: closed
closed: 2026-12-07
announced: n/a
release: 1.5.0
cut: ae21ae1d97e7f3a8760cdf090ac8383dbfc6537a
by: Patrick Siemen
started: 2026-12-07T12:39Z
---
# 1.5.0

Failed in delivery. Tag `v1.5.0` on the cut commit f5ad11a; release workflow run 47822429061: tests, tarballs,
images and smoke tests green, the chart pushed (`sha256:06f41e93…`), then the chart attestation failed with "No
credentials found for registry ghcr.io", so the `release` job was skipped: no GitHub release, no chart attestation.
The images `:1.5.0`, `:1`, `:latest` and their variants are published. Fixed in #23 and shipped as 1.5.1, whose
checks also verified this release's `helm-chart` theme (ticked in `helm-chart.md`, run against 1.5.1). The chart package is
public: an anonymous `helm show chart … --version 1.5.0` works.
