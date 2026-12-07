#!/bin/sh
# Builds the image, starts it with ERIC_E2E_MANUFACTURER_ID and runs the end-to-end tests against it.
#   ERIC_E2E_MANUFACTURER_ID=12345 e2e/run.sh [go test flags]
set -eu
: "${ERIC_E2E_MANUFACTURER_ID:?set ERIC_E2E_MANUFACTURER_ID to your manufacturer ID}"
cd "$(dirname "$0")/.."
port=${ERIC_E2E_PORT:-18080}
docker buildx build --platform linux/amd64 --load -t eric-rest:e2e .
docker buildx build --target testdata --output type=local,dest=e2e/testdata .
docker rm -f eric-rest-e2e >/dev/null 2>&1 || true
docker run -d --name eric-rest-e2e --platform linux/amd64 -p "127.0.0.1:$port:8080" \
  -e ERIC_MANUFACTURER_ID="$ERIC_E2E_MANUFACTURER_ID" eric-rest:e2e >/dev/null
trap 'docker rm -f eric-rest-e2e >/dev/null' EXIT
i=0
until curl -fsS -o /dev/null "localhost:$port/healthz" 2>/dev/null; do
  i=$((i + 1)); [ "$i" -lt 60 ] || { docker logs eric-rest-e2e; exit 1; }; sleep 1
done
ERIC_E2E_URL="http://localhost:$port" go test -tags e2e -count=1 "$@" ./e2e
