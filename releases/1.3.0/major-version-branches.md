---
bump: minor — documents a compatibility promise; the release workflow changes which tags a release moves
covers: |
  832b370 Keep major versions compatible and give each one a branch
  f7fe234 Publish the project page from the default branch, the current major version
area: packages
---
# major-version-branches

Semver with full backwards compatibility within a major version, one branch per major version (`1.x`, `main` is
the next one), and upgrade entries that become an `UPGRADING-X.0.md` per major version.

## Pre-release

- [x] Before the preflight: the branch `1.x` exists on origin, created from `main` at the commit this release is
      cut from, with the same branch rule as `main`, and is the repository's default branch. Why: from this
      release on, `1.y.z` releases come from `1.x` (RELEASING.md, Versioning). Creating the branch rule and changing
      the default branch are repository settings — ask the user.
- [x] The `github-pages` environment allows deployments from `*.x` next to `main`. Why: the project page now
      deploys from the default branch, and the environment's branch policy only lists `main`.

## Sequencing & timing

- The first release from `1.x`. After it, merge `1.x` up into `main` with a merge commit (RELEASING.md, Deliver
  the cut, step 4) — it should be empty, both branches start equal.

## After the release — required

## Verification

- [x] The release workflow's step "Is this the highest version" printed `latest=true`, `gh release view vX.Y.Z`
      is marked latest, and `:latest`, `:slim` and `:small-business` have the same digests as `:X.Y.Z`,
      `:X.Y.Z-slim` and `:X.Y.Z-small-business`.
- The `latest=false` path (a release of an older major version) can only run once `2.0.0` exists; checked only
  locally against the real tags (`v1.1.0` → `false`, `v1.2.0` → `true`).

## Backfills & migrations

No backfill.

## Cleanup & risks

- Merge-ups are manual. If they get forgotten, an automation that opens the `Merge 1.x into main` pull request on
  every push to `N.x` is the next step.

## Users notice

### Headline

### Need to know

### Also shipped

- A written compatibility promise: within a major version nothing breaks — API, options, log fields, image tags
  and the forms a package carries. Breaking changes wait for the next major version and come with an
  `UPGRADING-X.0.md`. Pin `<major>-<variant>` (e.g. `1-small-business`) to get every compatible update.
  Docs: https://github.com/siemendev/eric-rest/blob/main/VERSIONING.md
- `latest`, `slim` and the plain variant tags stay on the newest major version, also when an older one gets a fix.

### Fixed
