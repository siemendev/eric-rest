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
- Safe by default. A data set without a `Testmerker` (a real return) is only sent with `live: true`.
- Your manufacturer ID (Hersteller-ID) is set once on the service and written into every data set: into the
  TransferHeader and, for VAT and wage tax pre-returns, into Kz09.

The project page with the API reference: <https://siemendev.github.io/eric-rest/>.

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

Kubernetes, with the Helm chart that is released alongside every version:

```bash
helm install eric-rest oci://ghcr.io/siemendev/charts/eric-rest --set manufacturerId=12345
```

[`deploy/`](deploy/README.md) has the chart's options and ready-made setups for Kubernetes without Helm, Docker
Compose, Google Cloud Run, Azure Container Apps and AWS, with what to watch on each: ERiC handles one call at a time
per instance, so platforms that scale by concurrent requests need a low concurrency per instance.

### Options

Every option is a flag or an environment variable; the flag wins.

| Flag                  | Environment              | Default                              |
|-----------------------|--------------------------|--------------------------------------|
| `--manufacturer-id`   | `ERIC_MANUFACTURER_ID`   | required, five digits                |
| `--listen`            | `ERIC_LISTEN`            | `:8080`                              |
| `--lib-dir`           | `ERIC_LIB_DIR`           | `lib` next to the executable         |
| `--log-level`         | `ERIC_LOG_LEVEL`         | `info`                               |
| `--service-log-level` | `ERIC_SERVICE_LOG_LEVEL` | `info`                               |
| `--log-dir`           | `ERIC_LOG_DIR`           | unset                                |
| `--max-body`          | `ERIC_MAX_BODY`          | `32MB`                               |
| `--api-tokens`        | `ERIC_API_TOKENS`        | unset; comma-separated bearer tokens |
| `--api-tokens-file`   | `ERIC_API_TOKENS_FILE`   | unset; one bearer token per line     |
| `--tls-cert`          | `ERIC_TLS_CERT`          | unset; PEM certificate for HTTPS     |
| `--tls-key`           | `ERIC_TLS_KEY`           | unset; its PEM private key           |
| `--tls-client-ca`     | `ERIC_TLS_CLIENT_CA`     | unset; PEM bundle of client CAs      |

`ERIC_REST_LISTEN`, the old name of `ERIC_LISTEN`, still works but is deprecated: eric-rest logs a warning at
start-up, and the name goes away in 2.0. When both are set, `ERIC_LISTEN` wins.

`--max-body` is the largest request body eric-rest accepts, in bytes or with `KB`, `MB` or `GB` (powers of 1024);
a larger one is answered with `413`. The XML travels JSON-escaped and the certificate base64-encoded, so a body is
noticeably larger than the data set; raise the limit for very large E-Bilanz or KSt data sets.

eric-rest logs JSON lines to stdout, ERiC's own log included. `logger` tells them apart: `eric-rest` for the
service's records, `eric` for ERiC's, which carry its level and, after start-up, its `category`. Each has its own
level:

- `ERIC_SERVICE_LOG_LEVEL` filters the service's records (`logger: eric-rest`): `debug`, `info`, `warn`, `error`.
  `debug` adds the `/healthz` and `/metrics` requests; `warn` drops the access log.
- `ERIC_LOG_LEVEL` filters ERiC's records (`logger: eric`): `trace`, `debug`, `info`, `warn`, `error`. `warn`
  keeps its errors, such as validation findings, and drops its call tracing. It has no effect on the service's
  records.

With `ERIC_LOG_DIR` set, ERiC writes its own `eric.log` into that directory instead, and no ERiC records reach
stdout.

Every request gets one `request` record with its method, path, query, status, size and duration; `/healthz` and
`/metrics` log at debug level, so probes and scrapes stay out of the log. Request and response bodies and headers are never logged.

### Securing it

Out of the box eric-rest has no authentication: anyone who reaches it can send data sets under the operator's
manufacturer ID, and it logs a warning saying so at start-up. Keep it on a network only its callers reach, or
turn on one or both of the following. Either way, everything except `GET /healthz` is then protected, and a
request without valid credentials gets a `401`.

**API tokens.** With `ERIC_API_TOKENS` (comma-separated) or `ERIC_API_TOKENS_FILE` (one per line, for a mounted
secret) set, every request needs `Authorization: Bearer <token>`. Several tokens are accepted at once, so a token
can be rotated without downtime: add the new one, move the callers over, drop the old one. Tokens need at least 16
visible ASCII characters without spaces; generate them with `openssl rand -hex 32`. eric-rest refuses to start
with an empty or shorter one. Prefer the environment or the file over the flag, which shows up in process lists.
Tokens travel in clear text over plain HTTP, so use them with TLS or behind a proxy that terminates it.

```bash
curl -s localhost:8080/version -H "Authorization: Bearer $TOKEN"
```

**TLS.** With `ERIC_TLS_CERT` and `ERIC_TLS_KEY` (PEM files; the certificate may carry its chain) eric-rest speaks
HTTPS only, TLS 1.2 or newer. It reads the files again when they change, so renewing the certificate needs no
restart; replace the key along with the certificate, as a mismatched pair is ignored until both match.

**Client certificates (mutual TLS).** With `ERIC_TLS_CLIENT_CA`, a PEM bundle, every request needs a client
certificate signed by one of its CAs; it requires `ERIC_TLS_CERT` and `ERIC_TLS_KEY`. A certificate from another
CA fails the handshake. A connection without any certificate still completes it, but gets only `GET /healthz`, so
health probes need no certificate of their own; everything else answers `401`. Together with tokens, a request
needs both.

## API

The contract is [`api/openapi.yaml`](api/openapi.yaml), also served at `GET /openapi.yaml` with the running
version, and as JSON at `GET /openapi.json`. `GET /healthz` answers 204 once ERiC is loaded.

`GET /metrics` serves Prometheus metrics: `eric_rest_http_requests_total` and
`eric_rest_http_request_duration_seconds` by route (the endpoint's pattern, such as `/tax-offices/{number}`), method
and status; `eric_rest_eric_calls_total` and `eric_rest_eric_call_duration_seconds` by ERiC operation, with the
result `ok`, `rejected` (ERiC returned an error code), `failed` or `cancelled`; `eric_rest_eric_process_results_total`
by the return code of `/process` (`0` is success); and ERiC's queue, which runs one call at a time:
`eric_rest_eric_queue_waiting`, `eric_rest_eric_queue_running` and `eric_rest_eric_queue_wait_seconds`. Go's
runtime and process metrics come along.

A data set is a complete ELSTER XML document, TransferHeader and DatenTeil, sent as a JSON string. Three routes take
one:

| Endpoint                   | What it does                                                                     |
|----------------------------|----------------------------------------------------------------------------------|
| `POST /data-sets/validate` | validates the data set; with `"pdf": true` also prints it, as a preview          |
| `POST /data-sets/print`    | validates the data set and answers the PDF itself (`application/pdf`), a preview |
| `POST /data-sets/send`     | validates the data set and sends it to the tax office                            |

```bash
curl -s localhost:8080/data-sets/send -H 'Content-Type: application/json' -d @- <<EOF
{
  "xml": $(jq -Rs . < ustva.xml),
  "certificate": "$(base64 -w0 < certificate.pfx)",
  "pin": "123456",
  "pdf": true
}
EOF
```

`200` means the data set passed ERiC's checks and, when sent, the tax office server accepted it. The answer carries
ERiC's result XML (`result`), after a send the server's response XML (`serverResponse`), and the PDF when asked
for. What clients need most from the XML comes as JSON too: hints in `findings`, the Telenummer in `teleNumbers`,
and after a send the transfer ticket in `ticket` and the server's return codes in `server`. Should the PDF be
unreadable, `pdfError` says so instead; the data set was processed, and sent, all the same. When ERiC or the server
turns the data set down, the answer is a [`422`](#error-rejected) carrying the same fields. The data set formats are
documented in the ELSTER developer area.

A data set without a `Testmerker` is a real return: `/data-sets/send` sends it only with `"live": true`, and
refuses `live` for a data set that has one.

`dataTypeVersion`, ERiC's name for the data type and year such as `UStVA_2026`, may be left out: eric-rest then
reads it from the data set, from the TransferHeader's `Verfahren` and `DatenArt` and the `version` attribute of the
Nutzdaten root element, the way ERiC's Datenartversionmatrix names them. That covers the data types of every
Verfahren except E-Bilanz (its taxonomy is not in the XML), `IBANMeldung` and the `ElsterLohn2` notifications; the
annual returns from the year they moved to the new Nutzdaten structure (2019 to 2021, depending on the return);
UStVA and LStA from 2021; and `KapEStInvStG` from 2022. A data set eric-rest cannot name needs `dataTypeVersion`;
without it the answer is `400`. On the `/data-sets` routes a `dataTypeVersion` that contradicts the data set is a
`400` too; the deprecated `/process` passes it on to ERiC as before.

Around that, ERiC's helpers, answered as JSON:

| Endpoint                                            | What it does                                                                   |
|-----------------------------------------------------|--------------------------------------------------------------------------------|
| `GET /version`                                      | eric-rest's version, its package and the versions of the loaded ERiC libraries |
| `POST /identifiers/check`                           | checks a tax number, tax office number, tax ID, W-IdNr, IBAN, BIC or EW-Az     |
| `POST /tax-numbers/convert`                         | converts a tax number between ELSTER's 13 digits and the notice format         |
| `GET /states`                                       | the states' tax office numbers                                                 |
| `GET /states/{state}/tax-offices`                   | a state's tax offices                                                          |
| `GET /test-tax-offices`                             | the tax offices for test data sets                                             |
| `GET /tax-offices/{number}`                         | a tax office's addresses, contacts, bank accounts and opening hours            |
| `GET /data-types/{dataTypeVersion}/selection-lists` | the selection lists of a data type's open enumeration fields                   |
| `POST /certificates/inspect`                        | a certificate's properties; also tells whether the PIN is right                |
| `POST /data-retrieval/decrypt`                      | decrypts data fetched with ElsterDatenabholung                                 |

The `/data-sets` routes and the selection lists only know the forms of the running [package](#packages).

```bash
curl -s localhost:8080/tax-numbers/convert -H 'Content-Type: application/json' -d '{"notice":"181/815/08155","state":"91"}'
# {"elster":"9181081508155","notice":"181/815/08155"}
```

Every answer carries an `X-Request-ID` header: the caller's own, if it sent one of at most 128 letters, digits and
`._:-`, otherwise a generated one. Every log record of the request carries it as `requestId`.

ERiC is single-threaded, so an instance runs its ERiC calls one at a time, in the order they arrive. A send waits
for ELSTER's servers and holds up every request behind it; to handle more at once, run more instances. A request
whose client gives up while it waits never reaches ERiC, so a send whose caller is gone does not go out; the
access log shows it with status `499`. A call ERiC has already started runs to the end.

Without [API tokens or client certificates](#securing-it), anyone who reaches eric-rest can send data sets under
the operator's manufacturer ID.

### Deprecated routes

The routes of 1.0 keep working until 2.0 and answer as they did. Each answer carries `Deprecation: @1796601600` (the date they were deprecated) and a
`Link` header with `rel="successor-version"` naming the route to move to.

| Deprecated                               | Use instead                                                                       |
|------------------------------------------|-----------------------------------------------------------------------------------|
| `POST /process`                          | `POST /data-sets/validate`, or `POST /data-sets/send` with `send`'s fields at top |
| `POST /check`                            | `POST /identifiers/check`                                                         |
| `POST /tax-numbers`                      | `POST /tax-numbers/convert`                                                       |
| `GET /tax-offices/states`                | `GET /states`                                                                     |
| `GET /tax-offices?state=28`              | `GET /states/28/tax-offices`                                                      |
| `GET /tax-offices?test=true`             | `GET /test-tax-offices`                                                           |
| `GET /selection-lists/{dataTypeVersion}` | `GET /data-types/{dataTypeVersion}/selection-lists`                               |
| `POST /certificate`                      | `POST /certificates/inspect`                                                      |
| `POST /decrypt`                          | `POST /data-retrieval/decrypt`                                                    |

`/process` answers `200` whatever ERiC said, with `ok: false` when it turned the data set down, where the
`/data-sets` routes answer `422`. `dataTypeVersion` is optional on `/process` too.

### Errors

Every error answer is a JSON object with the fields of [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) (Problem
Details), plus the request's ID and, when ERiC returned one, its return code:

```json
{
  "type": "https://github.com/siemendev/eric-rest#error-rejected",
  "title": "ERiC rejected the input",
  "status": 422,
  "detail": "Ungültige Steuernummer.",
  "requestId": "3W4WGIZ4JOONEPD245TX5YCNL5",
  "error": "Ungültige Steuernummer.",
  "code": 610001034
}
```

The content type stays `application/json`. `error` repeats `detail` for older clients; it is deprecated and goes away
in 2.0. Plain HTTP errors (a malformed request, an unknown endpoint, a body over the limit, a failure of the service
itself) have the `type` `about:blank` and the HTTP status text as `title`. The others:

#### error-rejected

`422`: ERiC turned the input down; `code` and `detail` are its return code and text.

For a data set, on the `/data-sets` routes, the problem also carries what ERiC and the tax office server said about
it, as far as there is anything: the validation errors and hints in `findings` and ERiC's result XML in `result`;
after a send the server turned down, the transfer ticket in `ticket`, the server's return codes in `server` and its
response XML in `serverResponse`. Such a data set did go out: keep the ticket, and correct the data set before
sending it again.

```json
{
  "type": "https://github.com/siemendev/eric-rest#error-rejected",
  "title": "ERiC rejected the input",
  "status": 422,
  "detail": "Fehler während der Plausibilitätsprüfung, Datensatz nicht plausibel.",
  "requestId": "3W4WGIZ4JOONEPD245TX5YCNL5",
  "error": "Fehler während der Plausibilitätsprüfung, Datensatz nicht plausibel.",
  "code": 610001002,
  "findings": [
    {"severity": "error", "text": "Der Datensatz enthält keinen Zeitraum.", "payloadTicket": "1"}
  ],
  "result": "<EricBearbeiteVorgang xmlns=\"http://www.elster.de/EricXML/1.0/EricBearbeiteVorgang\">…</EricBearbeiteVorgang>"
}
```

#### error-no-data

`404`: ERiC has no data for the tax office or the data type's selection lists asked for.

#### error-testmerker-missing

`400`: the data set to send has no Testmerker, but `live` (`send.live` on `/process`) is not set; set it to file a
real return.

#### error-testmerker-present

`400`: `live` (`send.live` on `/process`) is set, but the data set still has a Testmerker.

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
in [VERSIONING.md](VERSIONING.md). Each major version comes with an `UPGRADING-vX.md` that says what to change.
Maintained: `1.x`.

## Development

```bash
go test ./...
golangci-lint run
go generate ./...   # after changing api/openapi.yaml
docker buildx build --target bundle --output type=local,dest=dist .
```

The project page is in [`site/`](site); the `pages` workflow publishes it with the API reference generated from
`api/openapi.yaml`.

Contributions are welcome; see [CONTRIBUTING.md](CONTRIBUTING.md), and [SECURITY.md](SECURITY.md) for reporting
vulnerabilities. What changed in each release is in [CHANGELOG.md](CHANGELOG.md).

Releases are built by GitHub Actions from a `v*` tag: a tarball and a multi-arch image on
`ghcr.io/siemendev/eric-rest` for each package, with and without `-slim`, each with a build provenance attestation
and the images with an SBOM. How a release is cut is in [RELEASING.md](RELEASING.md).

## Licence

eric-rest's code is MIT licensed ([LICENSE](LICENSE)). ERiC is not part of that licence; see above and
[NOTICE](NOTICE). eric-rest is not affiliated with or endorsed by the tax administration.
