# Changelog

What changed in each release of eric-rest. The newest release is at the top; every section is also the text of
its [GitHub release](https://github.com/siemendev/eric-rest/releases).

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
