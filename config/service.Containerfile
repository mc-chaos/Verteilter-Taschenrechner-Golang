# syntax=docker/dockerfile:1
# Shared build for the Go service binaries. Select the binary with
#   podman build --build-arg BINARY=operator -f config/service.Containerfile .
FROM docker.io/library/golang:1.27.5-alpine AS build
ARG BINARY
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN test -n "$BINARY" \
    && CGO_ENABLED=0 GOOS=linux go build \
       -trimpath -ldflags="-s -w" \
       -o /out/service ./cmd/"$BINARY"

FROM docker.io/library/alpine:3.20.2
RUN apk add --no-cache ca-certificates \
    && addgroup -g 65532 nonroot \
    && adduser -D -u 65532 -G nonroot nonroot
USER 65532:65532
COPY --from=build /out/service /usr/local/bin/service
ENTRYPOINT ["/usr/local/bin/service"]
