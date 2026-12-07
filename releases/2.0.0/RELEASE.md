---
status: closed
closed: 2026-12-07
announced: n/a
release: 2.0.0
cut: b330b76ae83839f1f32ca70e92b09565342229f0
by: Patrick Siemen
started: 2026-12-07T14:53Z
---
# 2.0.0

Live 2026-12-07: release workflow green; GitHub release `v2.0.0` is latest with 10 assets and starts with the
changelog section; `:2.0.0`, `:2` and `:latest` share one digest (amd64, arm64), `:2.0.0-slim`, `:2-slim` and `:slim`
another; `:1` stays on 1.6.0. Image and chart attestations verified, chart `appVersion: 2.0.0`. Branch `2.x` created
from the tag; the ruleset for `*.x` covers it.

Verified against the published image: everything in `remove-1x-deprecations`, and the e2e suite (without the
ELSTER send). The user made `2.x` the default branch; a `pages` run on `2.x` then published the
site, and the German and English pages were checked in the browser. Nothing open.
