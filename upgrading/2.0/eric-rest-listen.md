---
status: deprecated
area: operations
---
# `ERIC_REST_LISTEN` is gone; use `ERIC_LISTEN`

The listen address is only read from `ERIC_LISTEN` (or `--listen`), like every other option's `ERIC_*` name.

**Before**

    ERIC_REST_LISTEN=:9000

**After**

    ERIC_LISTEN=:9000

**What to do:** rename the variable. `ERIC_LISTEN` works since 1.x, and eric-rest logs a warning at start-up while
the old name is set.
