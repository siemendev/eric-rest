# Upgrading to eric-rest 2.0

2.0 removes what 1.x deprecated. Everything it asks of you works on 1.x already (since 1.4.0), so you can switch
your clients and settings first and upgrade afterwards. Nothing else changes: the data set routes, the helper
endpoints, the options and the images stay as they are.

Pin `ghcr.io/siemendev/eric-rest:1` (or `1-<variant>`) to stay on 1.x; it gets fixes, security fixes and ERiC
updates for six months after 2.0.0 ([VERSIONING.md](VERSIONING.md)).

## API

### The 1.0 routes are gone; `/data-sets/*` answers a rejected data set with `422`

The routes of 1.0 are removed. Their successors answer the same, with two differences on the data set routes:
the send fields sit at the top level instead of in a `send` object, and a data set ERiC rejects is answered with
`422` (a problem object that carries `findings`, and after a send `ticket` and `server`) instead of `200` with
`ok: false`. `ok` is gone.

| Removed                                        | Use                                                     |
|------------------------------------------------|---------------------------------------------------------|
| `POST /process` without `send`                 | `POST /data-sets/validate`                              |
| `POST /process` with `send`                    | `POST /data-sets/send`                                  |
| `POST /check`                                  | `POST /identifiers/check`                               |
| `POST /tax-numbers`                            | `POST /tax-numbers/convert`                             |
| `GET /tax-offices/states`                      | `GET /states`                                           |
| `GET /tax-offices?state=28`                    | `GET /states/28/tax-offices`                            |
| `GET /tax-offices?test=true`                   | `GET /test-tax-offices`                                 |
| `GET /selection-lists/{dataTypeVersion}`       | `GET /data-types/{dataTypeVersion}/selection-lists`     |
| `POST /certificate`                            | `POST /certificates/inspect`                            |
| `POST /decrypt`                                | `POST /data-retrieval/decrypt`                          |

**Before**

    POST /process
    {"dataTypeVersion": "UStVA_2026", "xml": "…", "send": {"certificate": "…", "pin": "…"}}

    200 {"ok": false, "code": 610301200, "result": "…", "findings": […]}

**After**

    POST /data-sets/send
    {"dataTypeVersion": "UStVA_2026", "xml": "…", "certificate": "…", "pin": "…"}

    422 {"type": "https://github.com/siemendev/eric-rest#error-rejected", "status": 422, "code": 610301200,
         "findings": […], …}

**What to do:** move each call to its successor; for the data set routes, treat `422` as "rejected" instead of
reading `ok`. Every successor exists since 1.x, where every 1.0 route answers with a `Link` header naming it, so
you can switch before you upgrade.

The removed routes answer `404`, except `GET /tax-offices/states`: it now reaches `GET /tax-offices/{number}` and
looks up a tax office numbered `states`.

Deprecated since 1.4.0.

### Error answers drop `error` and are `application/problem+json`

Error answers keep the RFC 9457 fields `type`, `title`, `status` and `detail`, plus `requestId` and `code`. The
`error` field, which repeated `detail`, is removed, and the content type becomes `application/problem+json`.

**Before**

    Content-Type: application/json
    {"type": "about:blank", "title": "Bad Request", "status": 400, "detail": "…", "requestId": "…", "error": "…"}

**After**

    Content-Type: application/problem+json
    {"type": "about:blank", "title": "Bad Request", "status": 400, "detail": "…", "requestId": "…"}

**What to do:** read `detail` instead of `error`, and accept `application/problem+json` wherever your client
checks the content type of an error. `detail` is in every error answer since 1.x, so you can switch before you
upgrade.

Deprecated since 1.4.0.

## Operations

### `ERIC_REST_LISTEN` is gone; use `ERIC_LISTEN`

The listen address is only read from `ERIC_LISTEN` (or `--listen`), like every other option's `ERIC_*` name.

**Before**

    ERIC_REST_LISTEN=:9000

**After**

    ERIC_LISTEN=:9000

**What to do:** rename the variable. `ERIC_LISTEN` works since 1.x, and 1.x logs a warning at start-up while the
old name is set. 2.0 ignores `ERIC_REST_LISTEN` and listens on `:8080` unless `ERIC_LISTEN` or `--listen` says
otherwise.

Deprecated since 1.4.0.

### `eric_rest_eric_process_results_total` is now `eric_rest_data_set_results_total`

The metric that counts ERiC's return codes for data sets was named after `/process`. With `/process` gone it is
named after the `/data-sets` routes it counts. The `code` label and its values stay the same.

**Before**

    eric_rest_eric_process_results_total{code="0"} 12

**After**

    eric_rest_data_set_results_total{code="0"} 12

**What to do:** rename the metric in dashboards, alerts and recording rules. The old name already counted the
`/data-sets` routes on 1.x, so the numbers continue where they were.
