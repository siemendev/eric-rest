---
status: removed
area: api
---
# The 1.0 routes are gone; `/data-sets/*` answers a rejected data set with `422`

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
