# Deploying eric-rest

eric-rest is one stateless container: no volume, no database, configured through environment variables, ready in
under a second, with `GET /healthz` for probes and `GET /metrics` for Prometheus. Anything that runs containers runs
it. This directory has ready-made setups for the common platforms:

| Platform                        | What to use                                    |
|---------------------------------|------------------------------------------------|
| Kubernetes, with Helm           | [the chart](#kubernetes-with-helm), `oci://ghcr.io/siemendev/charts/eric-rest` |
| Kubernetes, without Helm        | [`kubernetes/`](kubernetes), a Kustomize base  |
| A single host                   | [`compose.yaml`](compose.yaml)                 |
| Google Cloud Run                | [`cloud-run.yaml`](cloud-run.yaml)             |
| Azure Container Apps            | [one command](#azure-container-apps)           |
| AWS                             | [ECS on Fargate](#aws)                         |

Whatever the platform, three things matter:

- **One ERiC call at a time per instance.** ERiC is single-threaded, so an instance queues its requests, and a
  send waits for ELSTER's servers. Scale out with more instances, not bigger ones. On platforms that scale by
  concurrent requests (Cloud Run, Container Apps, Knative), set the concurrency per instance low, 1 to 4;
  otherwise they keep a single instance with a long queue. Half a CPU and 512 MB per instance are plenty.
- **Protect it.** Without [tokens or client certificates](../README.md#securing-it) anyone who reaches eric-rest
  can send data sets under your manufacturer ID. Every setup here turns on tokens or keeps it on an internal
  network.
- **Pick the package and variant.** The image tag names the forms it carries (see
  [Packages](../README.md#packages)); the `-slim` variants are about a third of the size, which shortens cold
  starts. Pin the major version (`1-small-business-slim`) to get compatible updates, or the full version to update
  deliberately.

ERiC is built for x86-64. The images also run on arm64 nodes, under emulation and noticeably slower; prefer amd64
nodes where you have the choice.

## Kubernetes with Helm

The chart is released with eric-rest itself: chart version 1.5.0 runs eric-rest 1.5.0. It is published as an OCI
artifact with a build provenance attestation, like the images.

```bash
kubectl create namespace eric-rest
kubectl -n eric-rest create secret generic eric-rest-tokens --from-literal tokens="$(openssl rand -hex 32)"
helm install eric-rest oci://ghcr.io/siemendev/charts/eric-rest --version 1.5.0 -n eric-rest \
  --set manufacturerId=12345 --set auth.existingSecret=eric-rest-tokens --set slim=true
helm test eric-rest -n eric-rest
```

The chart runs two replicas with a PodDisruptionBudget, a read-only root file system, no privileges, startup,
readiness and liveness probes on `/healthz`, and a short pre-stop pause so a rollout drops no requests. The values
that matter most:

| Value                                  | Default          | What it does                                                    |
|----------------------------------------|------------------|-----------------------------------------------------------------|
| `manufacturerId`                       | required         | your manufacturer ID, five digits                               |
| `package`, `slim`                      | `small-business`, `false` | which image variant runs                               |
| `image.tag`, `image.digest`            | the chart's version | another image; a digest wins over the tag                    |
| `replicaCount`                         | `2`              | instances, when autoscaling is off                              |
| `auth.existingSecret`, `auth.key`      | unset, `tokens`  | a Secret with one bearer token per line                         |
| `auth.tokens`                          | `[]`             | tokens to put into a Secret the chart creates instead           |
| `tls.existingSecret`                   | unset            | a `kubernetes.io/tls` Secret; HTTPS, renewals picked up live    |
| `tls.clientCA.existingSecret`, `.key`  | unset, `ca.crt`  | require client certificates from these CAs                      |
| `networkPolicy.enabled`, `.from`       | `false`, `[]`    | let only these peers in                                         |
| `autoscaling.enabled`                  | `false`          | a HorizontalPodAutoscaler, see below                            |
| `metrics.serviceMonitor.enabled`       | `false`          | a ServiceMonitor for the Prometheus Operator                    |
| `ingress.enabled`                      | `false`          | an Ingress                                                      |
| `logLevel`, `serviceLogLevel`, `maxBody` | `info`, `info`, `32MB` | the options of the same name                            |
| `env`                                  | `[]`             | more environment variables, as Kubernetes `EnvVar` entries      |

[`values.yaml`](helm/eric-rest/values.yaml) has them all, and the chart checks your values against its schema before
it installs anything. It needs Kubernetes 1.30 or newer.

**With cert-manager**, issue a certificate for the service's name and hand its Secret to the chart:
`tls.existingSecret=eric-rest-tls`. cert-manager's Secrets carry the CA as `ca.crt`, so the same issuer can sign
client certificates for `tls.clientCA`.

**Metrics.** With tokens on, `/metrics` needs one too. Give Prometheus its own token and reference it in the
ServiceMonitor's endpoint:

```yaml
metrics:
  serviceMonitor:
    enabled: true
    endpoint:
      authorization:
        credentials: {name: eric-rest-prometheus, key: token}
```

**Autoscaling.** CPU says little about eric-rest: a send spends its time waiting for ELSTER, and the requests behind
it wait in ERiC's queue. Scale on that queue instead, `eric_rest_eric_queue_waiting`, once it reaches the custom
metrics API, for example through [prometheus-adapter](https://github.com/kubernetes-sigs/prometheus-adapter):

```yaml
# prometheus-adapter
rules:
  custom:
    - seriesQuery: 'eric_rest_eric_queue_waiting{namespace!="",pod!=""}'
      resources:
        overrides:
          namespace: {resource: namespace}
          pod: {resource: pod}
      metricsQuery: 'sum(max_over_time(<<.Series>>{<<.LabelMatchers>>}[1m])) by (<<.GroupBy>>)'
```

```yaml
# eric-rest
autoscaling:
  enabled: true
  minReplicas: 2
  maxReplicas: 10
  targetCPUUtilizationPercentage: null
  targetQueueWaiting: "1"
```

## Kubernetes without Helm

[`kubernetes/`](kubernetes) is a Kustomize base with the same defaults as the chart: two replicas, a
PodDisruptionBudget, probes, a read-only root file system and tokens from the Secret `eric-rest-tokens`. Set your
manufacturer ID in `deployment.yaml` (or in an overlay), then:

```bash
kubectl -n eric-rest create secret generic eric-rest-tokens --from-literal tokens="$(openssl rand -hex 32)"
kubectl -n eric-rest apply -k deploy/kubernetes
```

Change the image variant with `images` in `kustomization.yaml`.

## A single host

[`compose.yaml`](compose.yaml) runs eric-rest with a token from the file `eric-rest-tokens`, a read-only root file
system and the port on localhost only:

```bash
openssl rand -hex 32 > eric-rest-tokens && chmod 644 eric-rest-tokens
docker compose up -d
```

## Google Cloud Run

Cloud Run pulls images from Artifact Registry, so copy the image there first, or point an Artifact Registry remote
repository at `ghcr.io`:

```bash
docker buildx imagetools create -t europe-west3-docker.pkg.dev/PROJECT/eric-rest/eric-rest:1-small-business-slim \
  ghcr.io/siemendev/eric-rest:1-small-business-slim
printf '%s' "$(openssl rand -hex 32)" | gcloud secrets create eric-rest-tokens --data-file=-
```

Then fill in [`cloud-run.yaml`](cloud-run.yaml) (image, manufacturer ID) and deploy it:

```bash
gcloud run services replace deploy/cloud-run.yaml --region europe-west3
```

It sets a concurrency of 2 per instance, keeps one instance warm, takes its token from Secret Manager and only
accepts traffic from inside your VPC (`ingress: internal`). Cloud Run's own IAM check is off, because it would claim
the `Authorization` header eric-rest's tokens travel in. Give the service account access to the secret
(`roles/secretmanager.secretAccessor`). The same in one command:

```bash
gcloud run deploy eric-rest --region europe-west3 \
  --image europe-west3-docker.pkg.dev/PROJECT/eric-rest/eric-rest:1-small-business-slim \
  --concurrency 2 --min-instances 1 --max-instances 10 --cpu 1 --memory 512Mi \
  --execution-environment gen2 --ingress internal --no-invoker-iam-check \
  --set-env-vars ERIC_MANUFACTURER_ID=12345 --set-secrets ERIC_API_TOKENS=eric-rest-tokens:latest
```

## Azure Container Apps

Container Apps pulls from `ghcr.io` directly:

```bash
az containerapp create -n eric-rest -g RESOURCE_GROUP --environment ENVIRONMENT \
  --image ghcr.io/siemendev/eric-rest:1-small-business-slim \
  --ingress internal --target-port 8080 --cpu 0.5 --memory 1Gi \
  --min-replicas 1 --max-replicas 10 \
  --scale-rule-name requests --scale-rule-type http --scale-rule-http-concurrency 2 \
  --secrets api-tokens="$(openssl rand -hex 32)" \
  --env-vars ERIC_MANUFACTURER_ID=12345 ERIC_API_TOKENS=secretref:api-tokens
```

## AWS

ECS on Fargate pulls from `ghcr.io` directly; run the image as one container with port 8080, the environment
variables above and the target group's health check on `/healthz` (expect `204`). Put the tokens into Secrets
Manager and hand them in as `ERIC_API_TOKENS`. App Runner only pulls from ECR, so copy the image there first, as
for Cloud Run.

AWS Lambda is not a good fit: ERiC wants a process that lives longer than one request.
