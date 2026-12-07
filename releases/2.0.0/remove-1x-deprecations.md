---
bump: major — removes the 1.0 routes, the `error` field and the `ERIC_REST_LISTEN` option, changes the error content type and renames a metric
covers: |
  309daef Drop the ERIC_REST_LISTEN alias
  6b977bd Remove the 1.0 routes and the error field
  e73ac92 Describe 2.0 without the 1.0 routes and the error field
  c033590 Mark the 2.0 upgrade entries as removed
area: api
---
# remove-1x-deprecations

2.0 removes what 1.x deprecated: the 1.0 routes, the `error` field in error answers and the `ERIC_REST_LISTEN`
alias. Error answers become `application/problem+json`, and the data set metric is renamed after the routes it counts.

## Pre-release

- [x] `UPGRADING-v2.md` is written from `upgrading/2.0/` in the cut commit (VERSIONING.md, Releasing a major
      version). It holds four entries from this change: `v1-routes`, `error-field`, `eric-rest-listen` and
      `data-set-results-metric`. Why: the `Need to know` entries below point to it; without it 2.0's users have no
      upgrade guide.
      Done in the cut commit: four entries, `upgrading/2.0/` deleted.

## Sequencing & timing

Checked, nothing needed: no order between components; the service is one binary.

## After the release — required

Checked, nothing needed.

## Verification

Run against the published 2.0.0 image with the test manufacturer ID, as `RELEASING.md` allows. Tests use fakes;
nothing here was run against a real ERiC.

- [x] `docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=74931 ghcr.io/siemendev/eric-rest:2.0.0` starts and
      logs `listening` on `:8080`. With `-e ERIC_REST_LISTEN=:9000` added it still listens on `:8080` and logs no
      warning about the old name.
      Verified 2026-12-07 on `2.0.0` (amd64): `listening` on `:8080` with `version: v2.0.0`; with `ERIC_REST_LISTEN=:9000` still `:8080`, no warning.
- [x] `POST /process`, `POST /check` and `GET /tax-offices?state=28` answer `404` with
      `Content-Type: application/problem+json` and a body without `error`.
      Verified: all three `404`, `application/problem+json`, `{"type":"about:blank",…,"detail":"no such endpoint"}` without `error`.
- [x] `POST /data-sets/validate` with a broken test data set answers `422`, `Content-Type: application/problem+json`,
      with `findings` and no `error`.
      Verified with the own manufacturer ID (74931 is blocked by ERiC): `422`, `application/problem+json`, no `error`; `TestValidateReportsFindings` of the e2e suite got an `error` finding.
- [x] `GET /metrics` after that call lists `eric_rest_data_set_results_total{code="…"}` and no
      `eric_rest_eric_process_results_total`.
      Verified: `eric_rest_data_set_results_total{code="0"}`, `{code="610001002"}` and others; no `eric_rest_eric_process_results_total`.
- [x] `GET /openapi.yaml` has none of the removed paths and no `deprecated: true`.
      Verified: none of the removed paths, no `deprecated: true`. The e2e suite (all but the ELSTER send) passed against `2.0.0` too.

## Backfills & migrations

No backfill: the service keeps no state.

## Cleanup & risks

- `GET /tax-offices/states` is no `404`: it now matches `GET /tax-offices/{number}` and looks up a tax office
  numbered `states`. The upgrade entry says so.
- Clients that check for `application/json` on errors, read `error`, or use a removed route break on upgrade; the
  successors and `detail` exist since 1.x, so they could switch beforehand.

## Users notice

### Headline

### Need to know

- `breaking` — The 1.0 routes are gone: `/process`, `/check`, `/tax-numbers`, `/tax-offices/states`,
  `/tax-offices?state=|test=`, `/selection-lists/{dataTypeVersion}`, `/certificate` and `/decrypt`. Use their
  successors (`/data-sets/validate` and `/data-sets/send`, `/identifiers/check`, `/tax-numbers/convert`, `/states`,
  `/states/{state}/tax-offices`, `/test-tax-offices`, `/data-types/{dataTypeVersion}/selection-lists`,
  `/certificates/inspect`, `/data-retrieval/decrypt`); a rejected data set is a `422` instead of `ok: false`. See
  `UPGRADING-v2.md`.
  Affects: clients that still call a 1.0 route
- `breaking` — Error answers no longer carry `error` and are sent as `application/problem+json`. Read `detail`. See
  `UPGRADING-v2.md`.
  Affects: clients that read `error` or check for `application/json` on error answers
- `breaking` — `ERIC_REST_LISTEN` is no longer read; set `ERIC_LISTEN` (or `--listen`). See `UPGRADING-v2.md`.
  Affects: setups that set ERIC_REST_LISTEN
  Area: operations
- `breaking` — The metric `eric_rest_eric_process_results_total` is now `eric_rest_data_set_results_total`, same
  labels. Rename it in dashboards and alerts. See `UPGRADING-v2.md`.
  Affects: setups that scrape /metrics and use that metric
  Area: operations

### Also shipped

### Fixed
