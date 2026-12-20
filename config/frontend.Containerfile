# syntax=docker/dockerfile:1
# Build from the repository root:
#   podman build -f config/frontend.Containerfile .
FROM docker.io/library/golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath -ldflags="-s -w" \
    -o /out/frontend ./cmd/frontend

FROM docker.io/library/alpine:3.20.2
RUN apk add --no-cache ca-certificates \
    && addgroup -g 65532 nonroot \
    && adduser -D -u 65532 -G nonroot nonroot
USER 65532:65532
COPY --from=build /out/frontend /usr/local/bin/frontend
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/frontend"]
