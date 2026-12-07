---
bump: minor — new routes, fields, options and endpoints; every 1.0 route and field keeps working, only marked deprecated
covers: |
  40efe83 Keep /process passing a given dataTypeVersion on to ERiC
  6a4d673 Name the Deprecation date in the spec
  9fedcee Send the Deprecation header as an RFC 9745 date
  d616e13 Document the new routes and the deprecated ones
  4f0de56 Add consistent routes and deprecate the 1.0 ones
  4e215b6 Add /metrics, /openapi.json, ERIC_LISTEN and a service log level
  c539d57 Add optional bearer tokens, HTTPS and client certificates
  23ef9be Answer /process findings, ticket and server codes as JSON
  395f02b Answer every error with the fields of RFC 9457
  8534689 Let Close turn away waiting ERiC calls instead of panicking
  bf5927c Serve the running version in GET /openapi.yaml
  e1a76cb Drop the unreachable missing-manufacturer-ID answer
  65dc1c3 Report a requested PDF that could not be read
  cb05c0f Make the request body limit configurable and answer 413 over it
  d0499f0 Document the ERiC queue, request IDs and the missing authentication
  ad2b5f7 Log every request with a request ID
  2db25d4 Skip ERiC calls whose request ended while queued
  d5e1097 Answer bad requests with the reason, always as JSON
area: api
---
# api-usability

A round of API and operations improvements: consistent routes, JSON findings, standard error bodies, optional
authentication and TLS, metrics and request logging, all backwards compatible with 1.x.

## Pre-release

Checked, nothing needed: no companion change; every new option is off or has a default, so existing deployments
start unchanged.

## Sequencing & timing

Checked, nothing needed.

## After the release — required

Checked, nothing needed.

## Verification

Run against the published image with the test manufacturer ID, as `RELEASING.md` allows. Nothing here was run
against a real ERiC: all tests use fakes.

- [x] `docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=74931 ghcr.io/siemendev/eric-rest:X.Y.Z` logs one
      `WARN` that the service is unauthenticated, then `listening`.
      Verified 2026-12-07 on `:1.4.0` (amd64): WARN "no authentication…", then `listening` with `version: v1.4.0`.
- [x] `GET /states`, `GET /states/28/tax-offices`, `GET /test-tax-offices`, `GET /tax-offices/2806` and
      `GET /data-types/UStVA_2026/selection-lists` answer 200 with JSON; the deprecated `GET /tax-offices/states`
      answers the same body plus `Deprecation: @1796601600` and a `Link` header naming `/states`.
      Verified: all 200 JSON; the old route has the same body, `Deprecation: @1796601600`, `Link: </states>`. UStVA_2026 has no selection lists (ERiC: 404 `error-no-data`, correct); `ESt_2025` answers 200.
- [x] `POST /data-sets/validate` with a valid UStVA test data set (Testmerker `700000004`) and without
      `dataTypeVersion` answers 200: the version is derived from the XML. With a field broken on purpose it
      answers 422 with `type` ending `#error-rejected` and a non-empty `findings` list whose entries carry `text`.
      If `findings` is empty while `result` holds ERiC's errors, the element names in
      `internal/server/result.go` don't match the real ERiC output.
      Open: ERiC turns the test manufacturer ID 74931 down before validating ("Hersteller-ID ist gesperrt", 610301202), so no real findings come back. Seen: `422` `error-rejected` with code and detail, and no `dataTypeVersion` was needed (derived). Needs a run with the operator's own manufacturer ID.
      Verified 2026-12-07 on `1.4.0` with the own manufacturer ID: valid UStVA_2026 without `dataTypeVersion` → `200`, `code: 0`; `Kz83` as `190` → `422` `#error-rejected`, one `findings` entry with `text` (Kz83 money format).
- [x] `POST /data-sets/print` with the valid data set answers `Content-Type: application/pdf` and a file that opens
      as a PDF with a preview watermark.
      Open for the same reason: answers the `422` `error-rejected` problem as JSON; the PDF path needs a manufacturer ID ERiC accepts.
      Verified: `200`, `Content-Type: application/pdf`, a one-page PDF headed "*** Vorschau ***" with the diagonal "Vorschau" watermark.
- [x] `POST /process` without `send` still answers 200 with `ok`, `code` and `result` exactly as in 1.2, now also
      with `findings`.
      Open: answers `200`, `ok: false`, `code` and `message` as in 1.2, with `Deprecation` and two `Link` successors; `findings` and `result` can only be seen once ERiC validates (own manufacturer ID).
      Verified: valid → `200` `ok: true`, `code: 0`, `result`; broken → `200` `ok: false`, `code: 610001002`, `result` and one `findings` entry; `Deprecation: @1796601600` on both.
- [x] A request with malformed JSON answers 400 with `type`, `title`, `status`, `detail`, `requestId` and `error`,
      `Content-Type: application/json`; the response carries `X-Request-ID`, and the access log has a `request`
      record with the same `requestId`.
      Verified: `400` `about:blank` with detail "syntax error at byte 10", `requestId` and `error`, `Content-Type: application/json`; `X-Request-Id: verify-1-4-0` echoed and the `request` log record carries it.
- [x] `GET /metrics` shows `eric_rest_http_requests_total` with a `route` label of the matched pattern and
      `eric_rest_eric_calls_total` after the calls above.
      Verified: `eric_rest_http_requests_total{route="/data-types/{dataTypeVersion}/selection-lists",…}` and `eric_rest_eric_calls_total` by operation and result.
- [x] With `-e ERIC_API_TOKENS=<a 16+ character token>`: `GET /version` without the token answers 401 with
      `WWW-Authenticate: Bearer realm="eric-rest"`, with it 200; `GET /healthz` answers 204 without it.
      Verified: `/healthz` 204 without token, `/version` 401 with `WWW-Authenticate: Bearer realm="eric-rest"`, 200 with it; the token does not appear in the log.
- [x] The arm64 image passes the first two checks too.
      Verified with `--platform linux/arm64`: same WARN and `listening`, `/states` 200, the old route with its headers.

## Backfills & migrations

No backfill: the service is stateless.

## Cleanup & risks

- The derivation of `dataTypeVersion` from the XML follows the matrix of ERiC 45. A data type added by a later
  ERiC gets a 400 asking for `dataTypeVersion` until the table in `internal/server` learns it; check it with
  every ERiC update.
- The JSON findings, ticket and server fields were built from ERiC's documentation and hand-written fixtures, not
  from a real send. A server rejection in the other documented format (`EricGetErrormessagesFromXMLAnswer`) would
  leave `server` empty and log a warning; the raw XML is still returned.
- 2.0 removes the 1.0 routes, the `error` field and the `ERIC_REST_LISTEN` alias; the upgrade entries are in
  `upgrading/2.0/` (`v1-routes`, `error-field`, `eric-rest-listen`).
- `/data-sets/*` turn a `dataTypeVersion` that contradicts the data set down with 400; the deprecated `/process`
  passes it on to ERiC as 1.0 did.

## Users notice

### Headline

- `/process` now answers ERiC's validation findings, the transfer ticket and the tax office server's return codes
  as JSON (`findings`, `ticket`, `server`, `teleNumbers`), so clients no longer parse XML out of the answer. The
  raw `result` and `serverResponse` XML stay.
  Docs: https://github.com/siemendev/eric-rest#api

### Need to know

- `action` — Move to the new, consistent routes: `POST /data-sets/validate`, `/data-sets/send`,
  `/data-sets/print`, `/identifiers/check`, `/tax-numbers/convert`, `/certificates/inspect`,
  `/data-retrieval/decrypt`, and `GET /states`, `/states/{state}/tax-offices`, `/test-tax-offices`,
  `/data-types/{dataTypeVersion}/selection-lists`. The 1.0 routes keep working until 2.0 and answer with a
  `Deprecation` and a `Link` header naming their successor. The new `/data-sets/*` routes answer a rejected data
  set with 422 (findings included) instead of 200 with `ok: false`.
  Affects: everyone
  Docs: https://github.com/siemendev/eric-rest#deprecated-routes
- Every error answer now carries the RFC 9457 fields `type`, `title`, `status`, `detail` plus `requestId`;
  `error` and `code` stay. Bad requests say what is wrong instead of "invalid request", and every error is JSON,
  including unknown paths (404) and wrong methods (405).
  Docs: https://github.com/siemendev/eric-rest#errors
- `action` — Read `detail` instead of `error` in error answers; `error` goes away in 2.0, and error answers then
  come as `application/problem+json`.
  Affects: clients that read `error` or check the content type of error answers
- The request body limit went from a fixed 4 MB to 32 MB, configurable with `ERIC_MAX_BODY`; a larger body gets a
  413 instead of a 400.
- `action` — Rename `ERIC_REST_LISTEN` to `ERIC_LISTEN`. The old name still works and logs a warning; it goes away
  in 2.0.
  Affects: setups that set ERIC_REST_LISTEN
- A request whose client gave up while waiting for ERiC is no longer run, so a send whose caller is gone does not
  go out. ERiC calls still run one at a time per instance; the README now says so.

### Also shipped

- Optional authentication: bearer tokens (`ERIC_API_TOKENS`, `ERIC_API_TOKENS_FILE`), HTTPS
  (`ERIC_TLS_CERT`, `ERIC_TLS_KEY`, reloaded on change) and client certificates (`ERIC_TLS_CLIENT_CA`). Off by
  default; without them eric-rest warns at start-up.
  Area: security
  Docs: https://github.com/siemendev/eric-rest#securing-it
- `POST /data-sets/print` answers the PDF itself as `application/pdf`.
- `dataTypeVersion` is optional on `/process` and `/data-sets/*` for most data types; eric-rest reads it from the
  XML.
- `GET /metrics` in Prometheus format: requests, ERiC calls and the ERiC queue.
  Area: operations
- An access log record per request and an `X-Request-ID` header, taken from the caller or generated, on every
  answer and log record.
  Area: operations
- `ERIC_SERVICE_LOG_LEVEL` filters eric-rest's own log; `ERIC_LOG_LEVEL` still filters only ERiC's.
  Area: operations
- `GET /openapi.json`, and both spec documents now name the running version.
- `/process` reports a requested PDF it could not read in `pdfError` instead of leaving it out silently.

### Fixed

- Shutting down while requests still waited for ERiC could crash the process; they now get an error and the
  service stops cleanly.
  Area: operations
