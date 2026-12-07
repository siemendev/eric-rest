# eric-rest

[![ci](https://github.com/siemendev/eric-rest/actions/workflows/ci.yaml/badge.svg)](https://github.com/siemendev/eric-rest/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/siemendev/eric-rest)](https://github.com/siemendev/eric-rest/releases/latest)
[![Go Report Card](https://goreportcard.com/badge/github.com/siemendev/eric-rest)](https://goreportcard.com/report/github.com/siemendev/eric-rest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

A small HTTP service with an OpenAPI contract around ERiC, the C library the German tax administration provides
for submitting tax data to ELSTER. Your application talks JSON over HTTP; eric-rest validates the data set,
prints it as PDF if asked, and sends it.

All of eric-rest's own code is in this repository, so you can read exactly what runs next to your certificates.
ERiC itself is not: the build downloads the official package from the tax administration's download server and
checks it against a pinned SHA-256.

- Stateless. The certificate and its PIN come with each send request; nothing is stored.
- Safe by default. A data set without a `Testmerker` (a real return) is only sent with `send.live: true`.
- Your manufacturer ID (Hersteller-ID) is set once on the service and written into every data set.

## Before you start: ERiC's licence

ERiC is licensed by the Bayerisches Landesamt für Steuern, not by this project. To use eric-rest you need your own
access to the ELSTER developer area (<https://www.elster.de/elsterweb/entwickler>), where you accept ERiC's licence
agreement and apply for your own manufacturer ID. eric-rest does not start without one. The licence agreement ships
as `ERiC-lizenz.pdf` in every release and image.

## Run it

eric-rest comes in four packages that differ only in the forms they carry; see
[Packages](#packages). `latest` is `small-business`.

Docker (`linux/amd64` natively, `linux/arm64` under emulation, see below):

```bash
docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=12345 ghcr.io/siemendev/eric-rest:small-business
curl -s localhost:8080/openapi.yaml
```

Binary (Linux x86-64): download `eric-rest_<version>_<package>_linux_amd64.tar.gz` from the
[releases](https://github.com/siemendev/eric-rest/releases); it contains the binary, the ERiC libraries in `lib/`
and ERiC's licence. Every file and image carries a build provenance attestation; see
[Verifying a release](SECURITY.md#verifying-a-release).

```bash
tar xzf eric-rest_*_small-business_linux_amd64.tar.gz && cd eric-rest_*_small-business_linux_amd64
./eric-rest --manufacturer-id 12345
```

### Options

Every option is a flag or an environment variable; the flag wins.

| Flag                | Environment            | Default                              |
|---------------------|------------------------|--------------------------------------|
| `--manufacturer-id` | `ERIC_MANUFACTURER_ID` | required, five digits                |
| `--listen`          | `ERIC_REST_LISTEN`     | `:8080`                              |
| `--lib-dir`         | `ERIC_LIB_DIR`         | `lib` next to the executable         |
| `--log-dir`         | `ERIC_LOG_DIR`         | `eric-rest` in the temp directory    |

## API

The contract is [`api/openapi.yaml`](api/openapi.yaml), also served at `GET /openapi.yaml`. `GET /healthz` answers
204 once ERiC is loaded.

`POST /process` validates a complete ELSTER XML data set, optionally prints it and sends it:

```bash
curl -s localhost:8080/process -H 'Content-Type: application/json' -d @- <<EOF
{
  "dataTypeVersion": "UStVA_2026",
  "xml": $(jq -Rs . < ustva.xml),
  "pdf": true,
  "send": { "certificate": "$(base64 -w0 < certificate.pfx)", "pin": "123456" }
}
EOF
```

The answer carries ERiC's return code (`ok`, `code`, `message`), its result XML (validation findings, transfer
ticket) and, after a send, the tax office server's response. The data set formats are documented in the ELSTER
developer area.

Around that, ERiC's helpers, answered as JSON:

| Endpoint                                 | What it does                                                               |
|------------------------------------------|----------------------------------------------------------------------------|
| `GET /version`                           | eric-rest's version and those of the loaded ERiC libraries and plugins     |
| `POST /check`                            | checks a tax number, tax office number, tax ID, W-IdNr, IBAN, BIC or EW-Az |
| `POST /tax-numbers`                      | converts a tax number between ELSTER's 13 digits and the notice format     |
| `GET /tax-offices/states`                | the states' tax office numbers                                             |
| `GET /tax-offices?state=28` or `?test=true` | a state's tax offices, or the test tax offices                             |
| `GET /tax-offices/{number}`              | a tax office's addresses, contacts, bank accounts and opening hours        |
| `GET /selection-lists/{dataTypeVersion}` | the selection lists of a data type's open enumeration fields               |
| `POST /certificate`                      | a certificate's properties; also tells whether the PIN is right            |
| `POST /decrypt`                          | decrypts data fetched with ElsterDatenabholung                             |

```bash
curl -s localhost:8080/tax-numbers -H 'Content-Type: application/json' -d '{"notice":"181/815/08155","state":"91"}'
# {"elster":"9181081508155","notice":"181/815/08155"}
```

When ERiC turns the input down, the answer is a `422` with ERiC's return code and text.

## Packages

ERiC's plugins for all forms and tax years come to about 1.4 GB. Each package carries `libericapi`, its
dependencies, `commonData` and the plugins for its forms, each from tax year 2022 on (four years back covers late
returns). Every package builds on the one before it.

| Package          | Adds                                                                                                   | Size   |
|------------------|--------------------------------------------------------------------------------------------------------|--------|
| `private`        | income tax (`ESt`), Datenabholung and Bescheiddaten, `Vollmachten`, `Einspruch`, `ElsterNachricht`     | 130 MB |
| `small-business` | VAT (`UStVA`, `USt`), `EUER`, trade tax (`GewSt`), `ZMDO`                                              | 250 MB |
| `company`        | corporate tax (`KSt`, `KStZ`, `GewStZ`), E-Bilanz (`Bilanz`), `FEIN`, `LStA`, `KapEStA`                | 650 MB |
| `full`           | every other plugin                                                                                     | 940 MB |

Images are tagged `<version>-<package>`, `<major>.<minor>-<package>`, `<major>-<package>` and `<package>`; the plain
version tags and `latest` are `small-business`. `GET /version` names the package. To build your own:

```bash
docker buildx build --build-arg ERIC_PACKAGE=company -t eric-rest .
docker buildx build --build-arg ERIC_PLUGINS="UStVA_* ESt_*" --build-arg ERIC_FROM_YEAR=2024 -t eric-rest .
```

ERiC exists for x86-64 only. The `arm64` image runs the amd64 binary under qemu's user-mode emulator inside the
container, next to an amd64 glibc root; the host needs no binfmt setup. It is slower, but fast enough for
validating and sending returns.

## Updating ERiC

The tax administration raises the minimum ERiC version every spring; older versions can no longer send. New forms
for the coming year arrive with the autumn release. To move to a new ERiC, set `ERIC_VERSION`, `ERIC_RELEASE` and
`ERIC_SHA256` at the top of the [`Dockerfile`](Dockerfile) and cut a release. With the autumn release, also move
`ERIC_FROM_YEAR` on by one.

## Development

```bash
go test ./...
golangci-lint run
go generate ./...   # after changing api/openapi.yaml
docker buildx build --target bundle --output type=local,dest=dist .
```

Contributions are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md), and [SECURITY.md](SECURITY.md) for reporting
vulnerabilities. What changed in each release is in [CHANGELOG.md](CHANGELOG.md).

Releases are built by GitHub Actions from a `v*` tag: the tarballs, and the multi-arch images on
`ghcr.io/siemendev/eric-rest`, each with a build provenance attestation and the images with an SBOM. How a release
is cut is in [RELEASING.md](RELEASING.md).

## Licence

eric-rest's code is MIT licensed ([LICENSE](LICENSE)). ERiC is not part of that licence; see above and
[NOTICE](NOTICE). eric-rest is not affiliated with or endorsed by the tax administration.
