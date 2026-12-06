# syntax=docker/dockerfile:1
# ERiC ships for x86-64 Linux only. The binary is always built for amd64: the amd64 image runs it natively, the arm64
# image runs it under qemu's user-mode emulator next to an amd64 glibc root, so the host needs no binfmt setup.
#
#   docker buildx build --platform linux/amd64,linux/arm64 -t eric-rest .
#   docker buildx build --target bundle --output type=local,dest=dist .   # binary, lib/ and ERiC's licence

ARG ERIC_VERSION=45.2.6.0
ARG ERIC_RELEASE=45
ARG ERIC_SHA256=f444804ff6865ac01d499dc43eab410ea3e2ca26799909e73388b7844e8eb3b7
# Plugins to keep, as globs on lib/plugins/libcheck<name>.so; the whole set is about 1.4 GB.
ARG ERIC_PLUGINS="UStVA_* USt_*"
ARG VERSION=dev

FROM --platform=$BUILDPLATFORM debian:trixie-slim AS eric
ARG ERIC_VERSION
ARG ERIC_RELEASE
ARG ERIC_SHA256
ARG ERIC_PLUGINS
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl unzip \
    && rm -rf /var/lib/apt/lists/*
RUN curl -fsSLo /tmp/eric.jar "https://download.elster.de/download/eric/eric_${ERIC_RELEASE}/ERiC-${ERIC_VERSION}-Linux-x86_64.jar" \
    && echo "${ERIC_SHA256}  /tmp/eric.jar" | sha256sum -c - \
    && unzip -q /tmp/eric.jar "ERiC-${ERIC_VERSION}/Linux-x86_64/lib/*" "ERiC-${ERIC_VERSION}/Linux-x86_64/lizenz.pdf" -d /tmp/eric \
    && src="/tmp/eric/ERiC-${ERIC_VERSION}/Linux-x86_64" \
    && mkdir -p /out/lib/plugins \
    && cp "$src/lib/libericapi.so" "$src/lib/libericxerces.so" "$src/lib/libeSigner.so" /out/lib/ \
    && cp "$src/lib/plugins/libcommonData.so" /out/lib/plugins/ \
    && for p in $ERIC_PLUGINS; do cp $src/lib/plugins/libcheck$p.so /out/lib/plugins/; done \
    && cp "$src/lizenz.pdf" /out/ERiC-lizenz.pdf \
    && echo "${ERIC_VERSION}" > /out/ERIC_VERSION \
    && rm -rf /tmp/eric /tmp/eric.jar

FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build
ARG VERSION
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY api ./api
COPY cmd ./cmd
COPY internal ./internal
RUN GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -I /lib64/ld-linux-x86-64.so.2 -X main.version=${VERSION}" -o /out/eric-rest ./cmd/eric-rest

FROM scratch AS bundle
COPY --from=eric /out/ /
COPY --from=build /out/eric-rest /eric-rest
COPY LICENSE README.md /

FROM --platform=$BUILDPLATFORM debian:trixie-slim AS qemu
RUN dpkg --add-architecture arm64 && apt-get update \
    && cd /tmp && apt-get download qemu-user:arm64 \
    && dpkg-deb -x qemu-user_*.deb /tmp/qemu \
    && cp /tmp/qemu/usr/bin/qemu-x86_64 /qemu-x86_64

FROM gcr.io/distroless/cc-debian13:nonroot AS image-amd64
COPY --from=bundle / /eric/
ENTRYPOINT ["/eric/eric-rest"]

FROM --platform=linux/amd64 gcr.io/distroless/cc-debian13:nonroot AS amd64root

FROM gcr.io/distroless/static-debian13:nonroot AS image-arm64
COPY --from=qemu /qemu-x86_64 /usr/bin/qemu-x86_64
COPY --from=amd64root / /amd64
COPY --from=bundle / /eric/
ENTRYPOINT ["/usr/bin/qemu-x86_64", "-L", "/amd64", "/eric/eric-rest"]

FROM image-${TARGETARCH}
ARG VERSION
ARG ERIC_VERSION
LABEL org.opencontainers.image.source="https://github.com/siemendev/eric-rest" \
      org.opencontainers.image.description="HTTP API with an OpenAPI contract for ERiC, the ELSTER library" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      io.github.siemendev.eric-rest.eric-version="${ERIC_VERSION}"
EXPOSE 8080
