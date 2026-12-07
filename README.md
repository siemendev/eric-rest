# eric-rest

[![ci](https://github.com/siemendev/eric-rest/actions/workflows/ci.yaml/badge.svg)](https://github.com/siemendev/eric-rest/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/siemendev/eric-rest)](https://github.com/siemendev/eric-rest/releases/latest)
[![Go Report Card](https://goreportcard.com/badge/github.com/siemendev/eric-rest)](https://goreportcard.com/report/github.com/siemendev/eric-rest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

**English** · [Deutsch](README.de.md)

A small HTTP service with an OpenAPI contract around ERiC, the C library the German tax administration provides
for submitting tax data to ELSTER. Your application talks JSON over HTTP; eric-rest validates the data set,
prints it as PDF if asked, and sends it.

All of eric-rest's own code is in this repository, so you can read exactly what runs next to your certificates.
ERiC itself is not: the build downloads the official package from the tax administration's download server and
checks it against a pinned SHA-256.

- Stateless. The certificate and its PIN come with each send request; nothing is stored.
- Safe by default. A data set without a `Testmerker` (a real return) is only sent with `send.live: true`.
- Your manufacturer ID (Hersteller-ID) is set once on the service and written into every data set.

The project page with the API reference: <https://siemendev.github.io/eric-rest/>, also in German.

## Why eric-rest exists

ERiC is the only way to send tax data to ELSTER, and it comes as a C library, built for x86-64 and PowerPC. To use
it, a program has to load it, call its functions with the right memory layout and keep it running in its own
process. Most software today is written in languages that cannot do that directly, or runs on machines ERiC was
never built for, such as arm64 servers. Our own applications were among them, so we put ERiC behind HTTP once, and
every application talks to that. Anything that can send an HTTP request can now validate and send tax data.

## Before you start: self-hosted, under your own licence

ERiC is licensed by the Bayerisches Landesamt für Steuern, not by this project. Its licence lets a software
manufacturer use ERiC only as part of their own software and does not allow passing that right on to others. So
there is no hosted eric-rest: every operator runs it for their own product, on their own infrastructure, under their
own ERiC licence and with their own manufacturer ID. That product may be a hosted service; eric-rest itself cannot be
offered to others.

1. Get access to the ELSTER developer area (<https://www.elster.de/elsterweb/entwickler>).
2. Accept ERiC's licence agreement there. It also ships as `ERiC-lizenz.pdf` in every release and image.
3. Apply for your own manufacturer ID. eric-rest does not start without one.
4. Run eric-rest next to your application, as below.

ERiC's licence also puts duties on your application, which eric-rest cannot take over as it has no user interface:

- Before your users use it, show them the tax administration's data protection notice and its information letter
  on the GDPR, and tell them that ERiC writes log files. The licence prescribes the texts.
- Your product's name must not contain "ELSTER". You may say that it works with ELSTER.

## Run it

eric-rest comes in four packages that differ only in the forms they carry, each also as a `-slim` variant with
only the current tax years; see [Packages](#packages). `latest` is `small-business`, `slim` is
`small-business-slim`.

Docker (`linux/amd64` natively, `linux/arm64` under emulation, see below):

```bash
docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=12345 ghcr.io/siemendev/eric-rest:small-business
curl -s localhost:8080/openapi.yaml
```

Binary (Linux x86-64): download `eric-rest_<version>_<variant>_linux_amd64.tar.gz` (for example
`small-business` or `small-business-slim`) from the [releases](https://github.com/siemendev/eric-rest/releases); it
contains the binary, the ERiC libraries in `lib/` and ERiC's licence. Every file and image carries a build
provenance attestation; see [Verifying a release](SECURITY.md#verifying-a-release).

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
| `--log-level`       | `ERIC_LOG_LEVEL`       | `info`                               |
| `--log-dir`         | `ERIC_LOG_DIR`         | unset                                |

eric-rest logs JSON lines to stdout, ERiC's own log included. `logger` tells them apart: `eric-rest` for the
service's records, `eric` for ERiC's, which carry its level and, after start-up, its `category`. `ERIC_LOG_LEVEL`
filters ERiC's records (`trace`, `debug`, `info`, `warn`, `error`); `warn` keeps its errors, such as validation
findings, and drops its call tracing. With `ERIC_LOG_DIR` set, ERiC writes its own `eric.log` into that directory
instead, and no ERiC records reach stdout.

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

| Endpoint                                    | What it does                                                                   |
|---------------------------------------------|--------------------------------------------------------------------------------|
| `GET /version`                              | eric-rest's version, its package and the versions of the loaded ERiC libraries |
| `POST /check`                               | checks a tax number, tax office number, tax ID, W-IdNr, IBAN, BIC or EW-Az     |
| `POST /tax-numbers`                         | converts a tax number between ELSTER's 13 digits and the notice format         |
| `GET /tax-offices/states`                   | the states' tax office numbers                                                 |
| `GET /tax-offices?state=28` or `?test=true` | a state's tax offices, or the test tax offices                                 |
| `GET /tax-offices/{number}`                 | a tax office's addresses, contacts, bank accounts and opening hours            |
| `GET /selection-lists/{dataTypeVersion}`    | the selection lists of a data type's open enumeration fields                   |
| `POST /certificate`                         | a certificate's properties; also tells whether the PIN is right                |
| `POST /decrypt`                             | decrypts data fetched with ElsterDatenabholung                                 |

`/process` and `/selection-lists` only know the forms of the running [package](#packages).

```bash
curl -s localhost:8080/tax-numbers -H 'Content-Type: application/json' -d '{"notice":"181/815/08155","state":"91"}'
# {"elster":"9181081508155","notice":"181/815/08155"}
```

When ERiC turns the input down, the answer is a `422` with ERiC's return code and text.

## Packages

ERiC's plugins for all forms and tax years come to about 1.4 GB. Each package carries `libericapi`, its
dependencies, `commonData` and the plugins for its forms. Every package builds on the one before it. Sizes are
unpacked, ERiC's libraries included.

Forms ERiC ships per tax year come back to 2016. The `-slim` variant of a package keeps them only from 2025 on,
enough for current returns and VAT pre-returns; take the full variant to file or correct older years.

| Package          | Adds                                                                                               | Size     | `-slim` |
|------------------|----------------------------------------------------------------------------------------------------|----------|---------|
| `private`        | income tax (`ESt`), Datenabholung and Bescheiddaten, `Vollmachten`, `Einspruch`, `ElsterNachricht` | 200 MB   | 90 MB   |
| `small-business` | VAT (`UStVA`, `USt`), `EUER`, trade tax (`GewSt`), `ZMDO`                                          | 450 MB   | 140 MB  |
| `company`        | corporate tax (`KSt`, `KStZ`, `GewStZ`), E-Bilanz (`Bilanz`), `FEIN`, `LStA`, `KapEStA`            | 1.1 GB   | 390 MB  |
| `full`           | every other plugin                                                                                 | 1.5 GB   | 600 MB  |

Images are tagged `<version>-<variant>`, `<major>.<minor>-<variant>`, `<major>-<variant>` and `<variant>`, where
the variant is a package with or without `-slim`. The plain version tags and `latest` are `small-business`;
`<version>-slim` and `slim` are `small-business-slim`. `<variant>`, `latest` and `slim` follow the newest major
version; pin `<major>-<variant>` to get every compatible update and nothing that breaks. `GET /version` names the
variant. To build your own:

```bash
docker buildx build --build-arg ERIC_PACKAGE=company --build-arg ERIC_SLIM=true -t eric-rest .
docker buildx build --build-arg ERIC_PLUGINS="UStVA_* ESt_*" --build-arg ERIC_SLIM=true --build-arg ERIC_FROM_YEAR=2024 -t eric-rest .
```

ERiC exists for x86-64 only. The `arm64` image runs the amd64 binary under qemu's user-mode emulator inside the
container, next to an amd64 glibc root; the host needs no binfmt setup. It is slower, but fast enough for
validating and sending returns.

## Updating ERiC

The tax administration raises the minimum ERiC version every spring; older versions can no longer send. New forms
for the coming year arrive with the autumn release. To move to a new ERiC, set `ERIC_VERSION`, `ERIC_RELEASE` and
`ERIC_SHA256` at the top of the [`Dockerfile`](Dockerfile) and cut a release. Once a tax year's returns are
done, move `ERIC_FROM_YEAR`, the first year the `-slim` variants keep, on by one.

## Versions

eric-rest follows semantic versioning and stays backwards compatible within a major version; what that covers is
in [VERSIONING.md](VERSIONING.md). Each major version comes with an `UPGRADING-X.0.md` that says what to change.
Maintained: `1.x`.

## Development

```bash
go test ./...
golangci-lint run
go generate ./...   # after changing api/openapi.yaml
docker buildx build --target bundle --output type=local,dest=dist .
```

The project page is in [`site/`](site), its German version in `site/de/`; the `pages` workflow publishes it with
the API reference generated from `api/openapi.yaml`.

Contributions are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md), and [SECURITY.md](SECURITY.md) for reporting
vulnerabilities. What changed in each release is in [CHANGELOG.md](CHANGELOG.md).

Releases are built by GitHub Actions from a `v*` tag: a tarball and a multi-arch image on
`ghcr.io/siemendev/eric-rest` for each package, with and without `-slim`, each with a build provenance attestation
and the images with an SBOM. How a release is cut is in [RELEASING.md](RELEASING.md).

## Licence

eric-rest's code is MIT licensed ([LICENSE](LICENSE)). ERiC is not part of that licence; see above and
[NOTICE](NOTICE). eric-rest is not affiliated with or endorsed by the tax administration.
