---
status: closed
closed: 2026-12-07
announced: n/a
release: 1.4.0
cut: bbd20ee57ed0cebe1b503dac26680c999ed82a07
by: Patrick Siemen
started: 2026-12-07T11:23Z
---
# 1.4.0

Live 2026-12-07 ~11:35Z. Tag `v1.4.0` on the cut commit 6067552; release workflow run 47809700314 green. Merge-up to
`main`: #19 (and #16 for the German README and project page).

Verified:
- GitHub release is latest, 8 tarballs + `.bin` + `SHA256SUMS`, text starts with the changelog section.
- `:1.4.0`, `:1`, `:latest`, `:small-business` share one digest, the `-slim` tags another; amd64 and arm64.
  `gh attestation verify oci://…:1.4.0` passes.
- On the published image (amd64 and arm64): start-up warning, helper routes and their deprecated twins with
  `Deprecation`/`Link`, the error format with request ID, `/metrics`, bearer tokens.

Open (1 theme, 3 items, all `api-usability`): ERiC turns the test manufacturer ID 74931 down before it validates,
so findings, the printed PDF and `/process`'s `findings`/`result` against a real ERiC can only be checked with the
operator's own manufacturer ID. Owed by Patrick Siemen.

Follow-up 2026-12-07: the three data set checks that needed a manufacturer ID ERiC accepts ran against `1.4.0`
with the operator's own ID and passed. Nothing open.
