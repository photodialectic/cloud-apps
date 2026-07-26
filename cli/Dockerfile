# Multi-stage build for the cloud-apps CLI.
# Build stage uses Go 1.26; runtime is a minimal alpine with ca-certificates.
# The resulting image is used by the repo-root `cloud-apps` wrapper so hosts
# don't need a Go install — they just need Docker.

FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/cloud-apps ./cmd/cloud-apps

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=builder /out/cloud-apps /usr/local/bin/cloud-apps
WORKDIR /workspace
ENTRYPOINT ["cloud-apps"]
