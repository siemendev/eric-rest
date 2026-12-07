# Changelog

What changed in each release of eric-rest. The newest release is at the top; every section is also the text of
its [GitHub release](https://github.com/siemendev/eric-rest/releases).

## 1.3.0 (2026-12-07)

Every package now also comes as a slim variant with only the current tax years, ERiC's log moves into the
service's JSON log on stdout, and every release can be verified with build provenance attestations.

### Action needed

- If you read ERiC's `eric.log` from the temp directory, set `ERIC_LOG_DIR` to the directory you want it in;
  without it eric-rest no longer writes an `eric.log`.

### The big things

**Slim images.** Every package now also comes as `-slim` with only the current tax years (2025 on), at about a
third of the size: `ghcr.io/siemendev/eric-rest:small-business-slim` is 140 MB instead of 450 MB. `slim` is short
for `small-business-slim`, and every release has a `-slim` tarball per package too.
See [Packages](https://github.com/siemendev/eric-rest#packages).

**Verifiable releases.** Every image and release file now carries a build provenance attestation, and images an
SBOM. `gh attestation verify` proves a file or image was built by this repository's release workflow; see
Verifying a release in [SECURITY.md](https://github.com/siemendev/eric-rest/blob/1.x/SECURITY.md).

### Good to know

- Packages without `-slim` carry every tax year ERiC ships again, back to 2016, instead of 2022 on as in 1.2.0.
  They grow accordingly (`small-business` from 250 to 450 MB); `latest` stays `small-business`.
- ERiC's log is now part of eric-rest's JSON log on stdout: one record per message with `"logger":"eric"`, its
  level and category; eric-rest's own records carry `"logger":"eric-rest"`. `ERIC_LOG_LEVEL` (`trace`, `debug`,
  `info`, `warn`, `error`; default `info`) filters it. See [Options](https://github.com/siemendev/eric-rest#options).
- eric-rest now promises backwards compatibility within a major version: the API, options, log fields, image tags
  and the forms a package carries. Breaking changes wait for the next major version and come with an
  `UPGRADING-X.0.md`. Pin `1-<variant>` (e.g. `1-small-business`) to get every compatible update; see
  [VERSIONING.md](https://github.com/siemendev/eric-rest/blob/1.x/VERSIONING.md).
- `latest`, `slim` and the plain variant tags stay on the newest major version, also when an older one gets a fix.
- `GET /version` names the variant (`small-business-slim`). Own builds choose it with `ERIC_SLIM=true`;
  `ERIC_FROM_YEAR` sets the first tax year a slim build keeps.
- Bundles and images contain `NOTICE`, which says that ERiC is under its own licence; `LICENSE` is plain MIT.
- Security reports go through GitHub's private vulnerability reporting.

### Fixed

- On shutdown eric-rest waits for running requests before it closes ERiC.

## 1.2.0 (2026-12-06)

eric-rest now comes in four packages that differ only in the forms they carry, so you pull only the ERiC plugins
you need. The default image carries everything it did before.

### The big things

Pick a package by its tag: `private` (income tax and the ELSTER mailbox), `small-business` (adds VAT, EÜR and
trade tax), `company` (adds corporate tax, E-Bilanz and payroll tax returns) or `full`. Each carries forms from tax
year 2022 on. Images are tagged `<version>-<package>`, and every package has its own release tarball. `GET /version`
names the package.

### Good to know

- Every package includes ElsterDatenabholung and ElsterBereitstellung, which `/decrypt` needs.
- Your own builds can pick plugins by hand with `ERIC_PLUGINS` and a first tax year with `ERIC_FROM_YEAR`.

## 1.1.0 (2026-12-06)

ERiC's helper functions are now available over HTTP.

### The big things

New endpoints check tax numbers, tax office numbers, tax IDs, W-IdNr, IBAN, BIC and EW-Az, convert tax numbers
between the ELSTER and the notice format, list tax offices with their addresses and opening hours, return a data
type's selection lists, read a certificate's properties (and whether its PIN is right), decrypt data fetched with
ElsterDatenabholung and report the versions of the loaded libraries. When ERiC turns the input down, the answer is
a `422` with ERiC's return code and text.

## 1.0.0 (2026-12-06)

The first release: an HTTP service with an OpenAPI contract around ERiC.

### The big things

`POST /process` validates an ELSTER data set, prints it as PDF if asked and sends it with the certificate and PIN
that come with the request. Nothing is stored. A data set without a Testmerker is only sent with
`send.live: true`, and your manufacturer ID is written into every data set. eric-rest ships as a Docker image for
`linux/amd64` and `linux/arm64` and as a tarball for Linux x86-64.

### Fixed

- The release binary starts on glibc systems.
