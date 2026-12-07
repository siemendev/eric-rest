---
bump: minor — a new published artifact (the Helm chart) and new deployment examples; nothing existing changes
covers: |
  e49e104 Add a Helm chart and deployment examples
  63fb978 Publish the Helm chart with every release
area: operations
---
# helm-chart

A Helm chart released with every version on `oci://ghcr.io/siemendev/charts/eric-rest`, plus ready-made setups in
`deploy/` for Kubernetes without Helm, Docker Compose, Google Cloud Run, Azure Container Apps and AWS.

## Pre-release

- [x] The `chart` job of the ci workflow is green on the release branch. (ci run on 1.x at ae21ae1: success) It installs the chart and the Kustomize
  base into a kind cluster with the published `1-small-business-slim` image; the release's own `chart` job only
  lints, packages and pushes. Must hold before the tag is pushed.

## Sequencing & timing

- The release workflow's new `chart` job runs after the image smoke tests and before the GitHub release; a failed
  push fails the release before anything is announced on GitHub. Images are already pushed by then, as before.
- The merge-up of this change to `main` has to add the German counterparts: a paragraph on the chart and `deploy/`
  under "Starten" in `README.de.md` and the same sentence in `site/de/index.html` (AGENTS.md: both languages in the
  same pull request). `1.x` has no German files, so this pull request could not.

## After the release — required

- [x] The first push creates the package `charts/eric-rest` on ghcr.io. A new GHCR package can start out private,
  and then `helm install oci://ghcr.io/siemendev/charts/eric-rest` fails for everyone with an authentication error.
  Check without logging in: `helm registry logout ghcr.io; helm show chart oci://ghcr.io/siemendev/charts/eric-rest --version X.Y.Z`.
  If that fails, the package's visibility has to be set to public under the package settings on GitHub
  (Packages → charts/eric-rest → Package settings → Change visibility) and linked to the repository — a repository
  setting, so the user does it. — Public already: anonymous `helm show chart` of 1.5.0 and 1.5.1 works.

## Verification

- [x] `helm show chart oci://ghcr.io/siemendev/charts/eric-rest --version X.Y.Z` without being logged in shows
  `version: X.Y.Z` and `appVersion: X.Y.Z`. — 1.5.1: version and appVersion 1.5.1, without login.
- [x] `gh attestation verify oci://ghcr.io/siemendev/charts/eric-rest:X.Y.Z --repo siemendev/eric-rest` passes. Not
  measured before: the attestation of a Helm OCI artifact was never tried in this repository. If it fails, look at
  the `chart` job's digest step first (it greps the digest out of `helm push`'s output). — Failed for 1.5.0
  (missing Docker login, fixed in #23); passes for 1.5.1.
- [x] The released chart installs and answers in a local kind cluster (local Docker test surface):

  ```bash
  kind create cluster --name eric-rest-release --wait 120s
  helm install eric-rest oci://ghcr.io/siemendev/charts/eric-rest --version X.Y.Z --kube-context kind-eric-rest-release \
    --set manufacturerId=74931 --set slim=true --wait --timeout 5m
  helm test eric-rest --kube-context kind-eric-rest-release
  kind delete cluster --name eric-rest-release
  ```

  Pass: `helm test` reports `Phase: Succeeded`, and the pod runs `ghcr.io/siemendev/eric-rest:X.Y.Z-small-business-slim`.
  — 1.5.1 in kind: deployed, `helm test` Succeeded, pods run `eric-rest:1.5.1-small-business-slim`.
- [x] The GitHub release text has the "Helm chart:" line with the version. — v1.5.1 has it, with `--version 1.5.1`.

## Backfills & migrations

Checked, nothing needed: no backfill; the service, its options and images are unchanged.

## Cleanup & risks

- The Cloud Run, Azure Container Apps and AWS setups were not run against those platforms (no account in this
  session); they are checked against the platforms' documentation only. The Compose file, the Kustomize base and the
  chart (defaults, tokens, TLS with client certificates, network policy, a rolling restart under load with 0 failed
  requests of 5,322) were run locally.
- The chart's values are now covered by the compatibility promise (VERSIONING.md): renaming a value is a major
  version.

## Users notice

### Headline

- eric-rest now comes with a Helm chart, released with every version:
  `helm install eric-rest oci://ghcr.io/siemendev/charts/eric-rest --set manufacturerId=12345`. It sets up two
  replicas with probes, a read-only file system and a PodDisruptionBudget, and takes API tokens, TLS and client
  certificates from Secrets; network policy, a ServiceMonitor and autoscaling on ERiC's queue are one value away.
  Docs: https://github.com/siemendev/eric-rest/tree/main/deploy#readme

### Need to know

### Also shipped

- Ready-made setups for Kubernetes without Helm (a Kustomize base), Docker Compose, Google Cloud Run, Azure
  Container Apps and AWS in `deploy/`, with the one setting that matters on serverless platforms: a low concurrency
  per instance, since ERiC handles one call at a time.
  Docs: https://github.com/siemendev/eric-rest/tree/main/deploy#readme

### Fixed
