---
status: removed
area: operations
---
# `ERIC_REST_LISTEN` is gone; use `ERIC_LISTEN`

The listen address is only read from `ERIC_LISTEN` (or `--listen`), like every other option's `ERIC_*` name.

**Before**

    ERIC_REST_LISTEN=:9000

**After**

    ERIC_LISTEN=:9000

**What to do:** rename the variable. `ERIC_LISTEN` works since 1.x, and 1.x logs a warning at start-up while the
old name is set. 2.0 ignores `ERIC_REST_LISTEN` and listens on `:8080` unless `ERIC_LISTEN` or `--listen` says
otherwise.
