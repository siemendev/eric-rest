# eric-rest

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

Docker (`linux/amd64` natively, `linux/arm64` under emulation, see below):

```bash
docker run --rm -p 8080:8080 -e ERIC_MANUFACTURER_ID=12345 ghcr.io/siemendev/eric-rest:latest
curl -s localhost:8080/openapi.yaml
```

Binary (Linux x86-64): download `eric-rest_<version>_linux_amd64.tar.gz` from the
[releases](https://github.com/siemendev/eric-rest/releases); it contains the binary, the ERiC libraries in `lib/`
and ERiC's licence.

```bash
tar xzf eric-rest_*_linux_amd64.tar.gz && cd eric-rest_*_linux_amd64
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

## What is in the image

Only the libraries a VAT return needs: `libericapi`, its dependencies and the plugins `UStVA_*`, `USt_*` and
`commonData`. ERiC's full plugin set is about 1.4 GB. Build your own image for other forms:

```bash
docker buildx build --build-arg ERIC_PLUGINS="UStVA_* USt_* ESt_2025 EUER_*" -t eric-rest .
```

ERiC exists for x86-64 only. The `arm64` image runs the amd64 binary under qemu's user-mode emulator inside the
container, next to an amd64 glibc root; the host needs no binfmt setup. It is slower, but fast enough for
validating and sending returns.

## Updating ERiC

The tax administration raises the minimum ERiC version every spring; older versions can no longer send. New forms
for the coming year arrive with the autumn release. To move to a new ERiC, set `ERIC_VERSION`, `ERIC_RELEASE` and
`ERIC_SHA256` at the top of the [`Dockerfile`](Dockerfile) and cut a release.

## Development

```bash
go test ./...
go generate ./...   # after changing api/openapi.yaml
docker buildx build --target bundle --output type=local,dest=dist .
```

Releases are built by GitHub Actions from a `v*` tag: the tarball, and the multi-arch image on
`ghcr.io/siemendev/eric-rest`.

## Licence

eric-rest's code is MIT licensed ([LICENSE](LICENSE)). ERiC is not part of that licence; see above.
eric-rest is not affiliated with or endorsed by the tax administration.
