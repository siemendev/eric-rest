---
status: closed
closed: 2026-12-07
announced: n/a
release: 1.3.0
cut: cf6f0a8e0009e3263f56ba9add61741fd5976fd5
by: Patrick Siemen
started: 2026-12-07T10:10Z
---
# 1.3.0

Live 2026-12-07 ~10:12Z: the first release from `1.x`. Tag `v1.3.0` on the cut commit 2ae3443; release workflow
run 47795848107 green (8 bundles, 8 images, 16 smoke jobs on amd64 and arm64). Merge-up to `main`: #13.

Verified:
- GitHub release is latest, 8 tarballs + `.bin` + `SHA256SUMS`, text starts with the changelog section.
- `:1.3.0`, `:1`, `:latest`, `:small-business` share one digest, `:1.3.0-slim`, `:1-slim`, `:slim`,
  `:small-business-slim` another; both amd64 and arm64. SBOM for both platforms.
- `gh attestation verify` passes for `oci://…:1.3.0` and the `private-slim` tarball (checksum matches
  `SHA256SUMS`); `NOTICE` is in the tarball and the image.
- `:1.3.0-slim` locally: `small-business-slim`, no `libcheck*_2024` or older, `ESt_2025` 200 / `ESt_2024` 404.
  `:1.3.0`: `small-business`, carries `libcheckustva_2017.so`.
- ERiC's start-up lines (`"logger":"eric"`) come before `listening`, also on arm64 under qemu; no `eric.log`
  without `ERIC_LOG_DIR`. A `POST /process` without `send` logs ERiC's errors as `ERROR` with a `category`
  (ERiC turned the test manufacturer ID down before schema validation, so these were its errors, not
  validation errors); with `ERIC_LOG_LEVEL=warn` only WARN/ERROR remain. With `ERIC_LOG_DIR=/tmp/ericlogs`
  stdout has no ERiC records and the file exists.

Nothing open. The project page from #10 shipped without a debrief (live since its merge, no release steps).
