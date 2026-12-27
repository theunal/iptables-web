# syntax=docker/dockerfile:1

# Build the static frontend on the build host architecture and reuse the same
# assets for every target platform. This avoids running Node/Vite under QEMU
# when building multi-arch images.
FROM --platform=$BUILDPLATFORM node:26-alpine AS frontend
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# Cross-compile the Go binary on the build host for the target platform.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS backend
ARG VERSION=dev
ARG BUILD_DATE=unknown
ARG TARGETOS=linux
ARG TARGETARCH
WORKDIR /src
COPY . ./
COPY --from=frontend /src/web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH:-$(go env GOARCH)} go build -trimpath \
      -ldflags "-s -w -X main.BuildVersion=${VERSION} -X main.BuildDate=${BUILD_DATE}" \
      -o /out/iptables-server .

FROM ubuntu:26.04
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates iptables \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=backend /out/iptables-server ./iptables-server
EXPOSE 10001
ENTRYPOINT ["/app/iptables-server"]
