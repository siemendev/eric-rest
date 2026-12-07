# Changelog

What changed in each release of eric-rest. The newest release is at the top; every section is also the text of
its [GitHub release](https://github.com/siemendev/eric-rest/releases).

## 2.0.0 (2026-12-07)

The first major version: it removes what 1.x deprecated. Every replacement already works on 1.x since 1.4.0, so
clients can switch first and upgrade afterwards. Besides that, the project page and README are now also in German.

### Upgrading

See [UPGRADING-v2.md](UPGRADING-v2.md) for each change with before, after and what to do. `1.x` gets fixes,
security fixes and ERiC updates until 2027-06-07; pin `ghcr.io/siemendev/eric-rest:1` to stay on it.

### Added

- The project page and the README are now also in German: <https://siemendev.github.io/eric-rest/de/> and
  `README.de.md`. The API reference stays in English.

### Changed

- Error answers are sent as `application/problem+json`.
- The metric `eric_rest_eric_process_results_total` is now `eric_rest_data_set_results_total`, with the same
  labels. Rename it in dashboards and alerts.

### Removed

- The 1.0 routes: `/process`, `/check`, `/tax-numbers`, `/tax-offices/states`, `/tax-offices?state=|test=`,
  `/selection-lists/{dataTypeVersion}`, `/certificate` and `/decrypt`. Use `/data-sets/validate` and
  `/data-sets/send`, `/identifiers/check`, `/tax-numbers/convert`, `/states`, `/states/{state}/tax-offices`,
  `/test-tax-offices`, `/data-types/{dataTypeVersion}/selection-lists`, `/certificates/inspect` and
  `/data-retrieval/decrypt`; a rejected data set is a `422` instead of `ok: false`.
- The `error` field in error answers; read `detail`.
- The `ERIC_REST_LISTEN` option; set `ERIC_LISTEN` or `--listen`.

## 1.6.0 (2026-12-07)

VAT and wage tax pre-returns no longer need the manufacturer ID in Kz09: eric-rest writes its own there, as it
already did in the TransferHeader.

### Changed

- For UStVA, Dauerfristverlängerung, Sondervorauszahlung and LStA, eric-rest puts its manufacturer ID at the start
  of Kz09, keeping any adviser details after the first `*`, and adds Kz09 where it is missing. ERiC rejects these
  data sets unless Kz09 starts with the same manufacturer ID as the TransferHeader, so clients no longer need to
  know the operator's ID. A data set that already carries the right ID is sent unchanged. The description of `xml`
  on `/data-sets/validate`, `/data-sets/print`, `/data-sets/send` and `/process` says so.

## 1.5.1 (2026-12-07)

The release of 1.5.0 stopped before its GitHub release was published. 1.5.1 is the same release, with the Helm
chart's build provenance attestation; use it instead of 1.5.0. What is new since 1.4.0 is under 1.5.0 below: a Helm
chart and ready-made deployment setups.

### Fixed

- The release workflow attests the Helm chart again. 1.5.0's images and chart are published, but without a GitHub
  release and without an attestation for the chart.

## 1.5.0 (2026-12-07)

A Helm chart for Kubernetes, released with every version from now on, and ready-made setups for the common
platforms. The service itself is unchanged.

### Added

**Helm chart.** eric-rest now comes with a Helm chart, released with every version:
`helm install eric-rest oci://ghcr.io/siemendev/charts/eric-rest --set manufacturerId=12345`. It sets up two
replicas with probes, a read-only file system and a PodDisruptionBudget, and takes API tokens, TLS and client
certificates from Secrets; network policy, a ServiceMonitor and autoscaling on ERiC's queue are one value away. See
[deploy/](https://github.com/siemendev/eric-rest/tree/main/deploy#readme).

- Ready-made setups for Kubernetes without Helm (a Kustomize base), Docker Compose, Google Cloud Run, Azure
  Container Apps and AWS in [deploy/](https://github.com/siemendev/eric-rest/tree/main/deploy#readme), with the
  one setting that matters on serverless platforms: a low concurrency per instance, since ERiC handles one call at
  a time.

## 1.4.0 (2026-12-07)

A big round of API and operations improvements: data set answers come as JSON, errors follow RFC 9457, a
consistent set of routes replaces the 1.0 ones, and eric-rest can now protect itself with tokens, HTTPS and client
certificates. Everything stays backwards compatible within 1.x.

### Added

**Consistent routes.** `POST /data-sets/validate`, `/data-sets/send`, `/data-sets/print`, `/identifiers/check`,
`/tax-numbers/convert`, `/certificates/inspect`, `/data-retrieval/decrypt`, and `GET /states`,
`/states/{state}/tax-offices`, `/test-tax-offices`, `/data-types/{dataTypeVersion}/selection-lists`. The
`/data-sets` routes answer a rejected data set with `422` (findings included) instead of `200` with `ok: false`,
and `POST /data-sets/print` answers the PDF itself as `application/pdf`. See
[API](https://github.com/siemendev/eric-rest#api).

**Findings and ticket as JSON.** Data set answers now carry ERiC's validation findings, the transfer ticket and the
tax office server's return codes as JSON (`findings`, `ticket`, `server`, `teleNumbers`), so clients no longer parse
XML out of the answer. The raw `result` and `serverResponse` XML stay.

**Optional authentication.** Bearer tokens (`ERIC_API_TOKENS`, `ERIC_API_TOKENS_FILE`, several at once for
rotation), HTTPS (`ERIC_TLS_CERT`, `ERIC_TLS_KEY`, reloaded when renewed) and client certificates
(`ERIC_TLS_CLIENT_CA`). All off by default; without them eric-rest warns at start-up that anyone who reaches it can
send under your manufacturer ID. See [Securing it](https://github.com/siemendev/eric-rest#securing-it).

- `GET /metrics` serves Prometheus metrics: requests, ERiC calls and the ERiC queue.
- Every request gets an access log record and an `X-Request-ID` header, taken from the caller or generated, which
  every log record of the request carries too.
- `ERIC_SERVICE_LOG_LEVEL` filters eric-rest's own log; `ERIC_LOG_LEVEL` still filters only ERiC's.
- `GET /openapi.json` serves the contract as JSON, and both spec documents name the running version.
- `/process` reports a requested PDF it could not read in `pdfError` instead of leaving it out silently.

### Changed

**Standard error answers.** Every error now carries the RFC 9457 fields `type`, `title`, `status` and `detail`,
plus `requestId`; `error` and `code` stay for now. Bad requests say what is wrong instead of "invalid request", and
every error is JSON, unknown paths and wrong methods included. See
[Errors](https://github.com/siemendev/eric-rest#errors).

- `dataTypeVersion` is optional for most data types; eric-rest reads it from the XML.
- The request body limit went from a fixed 4 MB to 32 MB, configurable with `ERIC_MAX_BODY`; a larger body gets a
  `413`.
- A request whose client gave up while waiting for ERiC is no longer run, so a send whose caller is gone does not
  go out. ERiC calls run one at a time per instance; to handle more at once, run more instances.

### Deprecated

- The 1.0 routes (`/process`, `/check`, `/decrypt`, …): move to the consistent routes above. They keep working until
  2.0 and answer with a `Deprecation` and a `Link` header naming their successor. See
  [Deprecated routes](https://github.com/siemendev/eric-rest#deprecated-routes).
- `error` in error answers: read `detail` instead. `error` goes away in 2.0, and error answers then come as
  `application/problem+json`.
- `ERIC_REST_LISTEN`: rename it to `ERIC_LISTEN`. The old name still works and logs a warning; it goes away in 2.0.

### Fixed

- Shutting down while requests still waited for ERiC could crash the process; they now get an error and the
  service stops cleanly.

## 1.3.0 (2026-12-07)

Every package now also comes as a slim variant with only the current tax years, ERiC's log moves into the
service's JSON log on stdout, and every release can be verified with build provenance attestations.

### Upgrading

- If you read ERiC's `eric.log` from the temp directory, set `ERIC_LOG_DIR` to the directory you want it in;
  without it eric-rest no longer writes an `eric.log`.

### Added

**Slim images.** Every package now also comes as `-slim` with only the current tax years (2025 on), at about a
third of the size: `ghcr.io/siemendev/eric-rest:small-business-slim` is 140 MB instead of 450 MB. `slim` is short
for `small-business-slim`, and every release has a `-slim` tarball per package too.
See [Packages](https://github.com/siemendev/eric-rest#packages).

**Verifiable releases.** Every image and release file now carries a build provenance attestation, and images an
SBOM. `gh attestation verify` proves a file or image was built by this repository's release workflow; see
Verifying a release in [SECURITY.md](https://github.com/siemendev/eric-rest/blob/1.x/SECURITY.md).

- eric-rest now promises backwards compatibility within a major version: the API, options, log fields, image tags
  and the forms a package carries. Breaking changes wait for the next major version and come with an
  `UPGRADING-X.0.md`. Pin `1-<variant>` (e.g. `1-small-business`) to get every compatible update; see
  [VERSIONING.md](https://github.com/siemendev/eric-rest/blob/1.x/VERSIONING.md).
- Own builds choose the slim variant with `ERIC_SLIM=true`; `ERIC_FROM_YEAR` sets the first tax year it keeps.
- Bundles and images contain `NOTICE`, which says that ERiC is under its own licence; `LICENSE` is plain MIT.
- Security reports go through GitHub's private vulnerability reporting.

### Changed

- ERiC's log is now part of eric-rest's JSON log on stdout: one record per message with `"logger":"eric"`, its
  level and category; eric-rest's own records carry `"logger":"eric-rest"`. `ERIC_LOG_LEVEL` (`trace`, `debug`,
  `info`, `warn`, `error`; default `info`) filters it. See [Options](https://github.com/siemendev/eric-rest#options).
- Packages without `-slim` carry every tax year ERiC ships again, back to 2016, instead of 2022 on as in 1.2.0.
  They grow accordingly (`small-business` from 250 to 450 MB); `latest` stays `small-business`.
- `latest`, `slim` and the plain variant tags stay on the newest major version, also when an older one gets a fix.
- `GET /version` names the variant (`small-business-slim`).

### Fixed

- On shutdown eric-rest waits for running requests before it closes ERiC.

## 1.2.0 (2026-12-06)

eric-rest now comes in four packages that differ only in the forms they carry, so you pull only the ERiC plugins
you need. The default image carries everything it did before.

### Added

**Packages.** Pick a package by its tag: `private` (income tax and the ELSTER mailbox), `small-business` (adds VAT,
EÜR and trade tax), `company` (adds corporate tax, E-Bilanz and payroll tax returns) or `full`. Each carries forms
from tax year 2022 on. Images are tagged `<version>-<package>`, and every package has its own release tarball.
`GET /version` names the package.

- Every package includes ElsterDatenabholung and ElsterBereitstellung, which `/decrypt` needs.
- Your own builds can pick plugins by hand with `ERIC_PLUGINS` and a first tax year with `ERIC_FROM_YEAR`.

## 1.1.0 (2026-12-06)

ERiC's helper functions are now available over HTTP.

### Added

New endpoints check tax numbers, tax office numbers, tax IDs, W-IdNr, IBAN, BIC and EW-Az, convert tax numbers
between the ELSTER and the notice format, list tax offices with their addresses and opening hours, return a data
type's selection lists, read a certificate's properties (and whether its PIN is right), decrypt data fetched with
ElsterDatenabholung and report the versions of the loaded libraries. When ERiC turns the input down, the answer is
a `422` with ERiC's return code and text.

## 1.0.0 (2026-12-06)

The first release: an HTTP service with an OpenAPI contract around ERiC.

### Added

`POST /process` validates an ELSTER data set, prints it as PDF if asked and sends it with the certificate and PIN
that come with the request. Nothing is stored. A data set without a Testmerker is only sent with
`send.live: true`, and your manufacturer ID is written into every data set. eric-rest ships as a Docker image for
`linux/amd64` and `linux/arm64` and as a tarball for Linux x86-64.

### Fixed

- The release binary starts on glibc systems.
