---
bump: minor — new option ERIC_LOG_LEVEL, and ERiC's log moves from a file to stdout by default
covers: |
  6e82640 Stream ERiC's log to stdout instead of eric.log
  cc39c3e Mark eric-rest's own log records with logger eric-rest
area: operations
---
# eric-log-streaming

ERiC's log goes into the service's JSON log on stdout instead of an `eric.log` file, unless `ERIC_LOG_DIR` is set.

## Pre-release

Checked, nothing needed: no companion change, no new configuration required to start.

## Sequencing & timing

## After the release — required

## Verification

- [ ] `docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=74931 ghcr.io/siemendev/eric-rest:X.Y.Z` prints
      ERiC's start-up lines (`"logger":"eric"`, e.g. `Version der ERiC Kernbibliotheken`) before `listening`.
- [ ] `POST /process` without `send` and with an invalid data set prints ERiC's validation errors as `ERROR`
      records with a `category`; with `-e ERIC_LOG_LEVEL=warn` only those remain.
- [ ] With `-e ERIC_LOG_DIR=/tmp/ericlogs` stdout carries no `"logger":"eric"` records and
      `/tmp/ericlogs/eric.log` exists in the container.
- [ ] The arm64 image (qemu) shows the same start-up lines: the log callback is the first ERiC → Go callback in
      the project and was only run locally on amd64 under emulation.

## Backfills & migrations

No backfill.

## Cleanup & risks

- At `info` ERiC traces every API call, about 150 lines for a single validation. Operators paying per log line
  may want `warn`.

## Users notice

### Headline

### Need to know

- ERiC's log is now part of eric-rest's JSON log on stdout: one record per message with `"logger":"eric"`, its
  level and category. eric-rest's own records carry `"logger":"eric-rest"`. `ERIC_LOG_LEVEL` (`trace`, `debug`, `info`, `warn`, `error`; default `info`) filters it.
  Docs: https://github.com/siemendev/eric-rest#options
- `action` — If you read `eric.log` from the temp directory, set `ERIC_LOG_DIR` to the directory you want it in;
  without it no `eric.log` is written any more.
  Affects: setups that collect ERiC's `eric.log` file

### Also shipped

### Fixed
