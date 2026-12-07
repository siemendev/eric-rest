---
status: deprecated
area: api
---
# Error answers drop `error` and are `application/problem+json`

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
