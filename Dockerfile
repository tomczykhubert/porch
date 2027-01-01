# syntax=docker/dockerfile:1
# Multi-arch image. The client and the binary are built on the build platform and the binary is
# cross-compiled for the target, so no emulation is needed. The final image has only the binary.

FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS client
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
# Writes to /src/internal/assets/dist.
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS server
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
COPY --from=client /src/internal/assets/dist/ internal/assets/dist/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/porch ./cmd/porch

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=server /out/porch /porch
USER nonroot:nonroot
EXPOSE 7672
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["/porch", "healthcheck"]
ENTRYPOINT ["/porch"]
