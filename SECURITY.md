# Security policy

eric-rest handles certificates, their PINs and tax data. Please report a vulnerability privately, not in a public
issue.

## Reporting

Use GitHub's private vulnerability reporting: **Security → Report a vulnerability** on
<https://github.com/siemendev/eric-rest/security/advisories/new>. You get an answer within a week. Once a fix is
released, the advisory is published with credit to you, unless you prefer otherwise.

Vulnerabilities in ERiC itself belong to its publisher, the Bayerisches Landesamt für Steuern, through the ELSTER
developer area. If one affects how eric-rest uses ERiC, report it here as well.

## Supported versions

Only the latest release receives fixes. The tax administration stops accepting old ERiC versions every spring, so
running an old release is not an option for sending anyway.

## Verifying a release

Every release file, image and Helm chart carries a build provenance attestation, made by the release workflow in this
repository:

```bash
gh attestation verify eric-rest_<version>_<variant>_linux_amd64.tar.gz --repo siemendev/eric-rest
gh attestation verify oci://ghcr.io/siemendev/eric-rest:<version>-<variant> --repo siemendev/eric-rest
gh attestation verify oci://ghcr.io/siemendev/charts/eric-rest:<version> --repo siemendev/eric-rest
```

The images also carry an SBOM:
`docker buildx imagetools inspect ghcr.io/siemendev/eric-rest:<version>-<variant> --format '{{ json .SBOM }}'`.
