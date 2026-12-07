---
bump: minor — the service now fills a field it left to callers; data sets that were rejected now pass, nothing that passed changes
covers: |
  ba4836a Put the manufacturer ID into Kz09 of VAT and wage tax pre-returns
area: api
---
# kz09-manufacturer-id

The service writes its manufacturer ID into Kz09 of UStVA, Dauerfristverlaengerung, Umsatzsteuersondervorauszahlung
and LStA data sets, not only into the TransferHeader.

## Pre-release

Checked, nothing needed: no option, no companion change; the ID comes from the existing `ERIC_MANUFACTURER_ID`.

## Sequencing & timing

Checked, nothing needed.

## After the release — required

Checked, nothing needed.

## Verification

Needs the operator's own manufacturer ID (`74931` is refused by ERiC) and ERiC's test certificate from
`docker buildx build --target testdata --output type=local,dest=e2e/testdata .`.

- [x] Start the published `X.Y.Z-company-slim` image with the own manufacturer ID and run
      `ERIC_E2E_URL=http://localhost:8080 ERIC_E2E_MANUFACTURER_ID=<id> go test -tags e2e -count=1 -v ./e2e` from the
      release's tag. Pass: every test passes, `TestLStA` runs instead of skipping, and `TestSend` gets server code
      `0`. A fail in `TestValidate`, `TestSend` or `TestKz09IsInsertedWhereMissing` with "Kennziffer 09" or
      "unterscheiden sich" means Kz09 was not rewritten: look at `withKz09` in `internal/server/manufacturer.go`.
      Verified 2026-12-07 on `1.6.0-company-slim` with the own manufacturer ID: 18 of 18 pass, `TestLStA` ran.
      `TestSend` was skipped locally (sending to ELSTER needs the user, RELEASING.md); the `e2e` workflow on the cut
      commit `07fbabb` ran it against ELSTER and passed.

## Backfills & migrations

No backfill: the service stores nothing.

## Cleanup & risks

- Kz09 is found by element name inside the four Steuerfall elements, with regular expressions like the
  TransferHeader's HerstellerID. Should a future form year move Kz09 away from right after Jahr, Zeitraum and
  Steuernummer, inserting a missing one would fail ERiC's schema check; replacing an existing one would not.

## Users notice

### Headline

### Need to know

### Also shipped

- VAT and wage tax pre-returns (UStVA, Dauerfristverlängerung, Sondervorauszahlung, LStA) no longer need the
  manufacturer ID in Kz09: the service puts its own there, keeping any adviser details after the first `*`, and
  adds Kz09 where it is missing. Clients no longer need to know the operator's ID. The description of `xml` on
  `/data-sets/validate`, `/data-sets/print`, `/data-sets/send` and `/process` says so.

### Fixed
