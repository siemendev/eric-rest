---
bump: patch — documentation only, no change to the service or its images
covers: |
  d3f8eb8 Offer the project page and README in German
area: docs
---
# german-docs

A German version of the project page (`/de/`) and of the README (`README.de.md`), next to the English ones,
which stay primary.

## Pre-release

Checked, nothing needed: the page goes live through the `pages` workflow on the merge to `main`, not through a
release.

## Sequencing & timing

## After the release — required

## Verification

- [x] <https://siemendev.github.io/eric-rest/de/> loads in German, with its fonts and styles; the `EN · DE` switch in
      the header leads to <https://siemendev.github.io/eric-rest/> and back. A page without styles means
      `style.css` is missing from the Pages artifact: look at the last `pages` run.
      Verified 2026-12-07 after the default branch moved to `2.x` and a `pages` run on it: German page with fonts
      and styles, `EN` leads to the English page. Before that `/de/` answered 404, as the site deploys only from the
      default branch, which was `1.x`.
- [x] The English page looks as before, with the `EN · DE` switch added at the right of the header.
      Verified: same layout, `EN · DE` at the right of the header.
- [x] `README.md` on GitHub links to `README.de.md` and back.
      Verified 2026-12-07 on `main`: both links present.

## Backfills & migrations

Checked, nothing needed: no backfill.

## Cleanup & risks

- The German texts must follow every change to the English ones; `AGENTS.md` now asks for both in the same pull
  request. The API reference stays English only.

## Users notice

### Headline

### Need to know

### Also shipped

- The project page and the README are now also in German: <https://siemendev.github.io/eric-rest/de/> and
  `README.de.md`. The API reference stays in English.
  Docs: https://siemendev.github.io/eric-rest/de/

### Fixed
