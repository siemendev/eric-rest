---
bump: minor — new image variants and build argument; no package loses forms
covers: |
  7ce51fd Build every package with all tax years and as a slim variant
area: packages
---
# slim-variants

Every package is built twice: with every tax year ERiC ships (back to 2016), and as `-slim` with only the current
tax years (from `ERIC_FROM_YEAR`, 2025).

## Pre-release

Checked, nothing needed: the variants come from the release workflow and the Dockerfile in this change; no
setting, secret or companion change.

## Sequencing & timing

- The release now runs 8 bundle jobs, 8 image builds and 16 smoke jobs (8 variants × amd64 and arm64), about twice
  as long as 1.2.0. The `full` images (about 1.5 GB unpacked) are the slowest.
- The build cache is now scoped per variant (`scope=<variant>`), so the first release after this change builds
  every image cold.

## After the release — required

## Verification

- [x] `gh release view vX.Y.Z` lists 8 tarballs, `private`…`full` each with and without `-slim`, plus the `.bin`
      and `SHA256SUMS`.
- [x] `docker buildx imagetools inspect` shows the same digest for `:X.Y.Z-small-business-slim`, `:X.Y.Z-slim` and
      `:slim`, and for `:X.Y.Z-small-business`, `:X.Y.Z` and `:latest`.
- [x] `docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=74931 ghcr.io/siemendev/eric-rest:X.Y.Z-slim`:
      `GET /version` reports `"package": "small-business-slim"`, lists no `libcheck*_2024.so` or older, and
      `GET /selection-lists/ESt_2025` answers 200 while `/selection-lists/ESt_2024` answers 404.
- [x] The same with `:X.Y.Z` (full): `GET /version` reports `small-business` and lists `libcheckustva_2017.so`.
- [x] The smoke jobs already check that every variant starts and names itself on both platforms; their result
      counts.

Measured locally before the release (unpacked bundles): private 200 / 90 MB, small-business 450 / 140 MB,
company 1.1 GB / 390 MB, full 1.5 GB / 600 MB (full / slim).

## Backfills & migrations

No backfill. Published 1.2.0 images and tarballs stay as they are.

## Cleanup & risks

- Once a tax year's returns are done, `ERIC_FROM_YEAR` in the Dockerfile moves on by one (README, Updating ERiC).
  Nothing reminds anyone of it yet.
- Plugins without a year in their name (`Bilanz_*` taxonomies, `Vollmachten`, …) are always kept, also in
  `-slim`; `company-slim` carries every E-Bilanz taxonomy.

## Users notice

### Headline

- **Slim images.** Every package now also comes as `-slim` with only the current tax years (2025 on), at about a
  third of the size: `ghcr.io/siemendev/eric-rest:small-business-slim` is 140 MB instead of 450 MB. `slim` is
  short for `small-business-slim`; every release has a `-slim` tarball per package too.
  Docs: https://github.com/siemendev/eric-rest#packages

### Need to know

- Packages without `-slim` carry every tax year ERiC ships again, back to 2016, instead of 2022 on as in 1.2.0.
  They gain forms and grow accordingly (`small-business` from 250 to 450 MB); `latest` stays `small-business`.
  Take the `-slim` variant if you only file current returns.

### Also shipped

- `GET /version` names the variant (`small-business-slim`). Own builds choose it with `ERIC_SLIM=true`;
  `ERIC_FROM_YEAR` sets the first tax year a slim build keeps.

### Fixed
