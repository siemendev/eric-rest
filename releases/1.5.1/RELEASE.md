---
status: closed
closed: 2026-12-07
announced: n/a
release: 1.5.1
cut: c05f588bc0bb1d082755687ed32122f6682031ea
by: Patrick Siemen
started: 2026-12-07T12:51Z
---
# 1.5.1

Live 2026-12-07. Tag `v1.5.1` on the cut commit aa7c20a; release workflow run 47824474751 green. Ships the
`chart-attestation` fix; the `helm-chart` theme of 1.5.0 was verified against this release (ticked in
`releases/1.5.0/helm-chart.md`).

Verified:
- GitHub release v1.5.1 is latest, 10 assets, text starts with the changelog section and has the Helm chart line.
- `:1.5.1`, `:1`, `:latest` share one digest, `:1.5.1-slim`, `:1-slim`, `:slim` another;
  `gh attestation verify` passes for the image and for `oci://ghcr.io/siemendev/charts/eric-rest:1.5.1`.
- The chart is public; installed from ghcr.io into kind with `slim=true`, `helm test` passed.
