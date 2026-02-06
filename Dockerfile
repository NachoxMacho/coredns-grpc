#syntax=docker/dockerfile:1.10
# Base Stage
FROM golang:1.25 AS base

WORKDIR /app

RUN go env -w GOMODCACHE=/root/.cache/go-build

# Dependencies
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/root/.cache/go-build go mod download

COPY . ./

FROM golangci/golangci-lint:v2.1.5 AS lint

WORKDIR /app

COPY --from=base /app/ ./
COPY --from=base /go/pkg/mod /go/pkg/mod

RUN --mount=type=cache,target=/root/.cache/go-build golangci-lint run

# Build Stage
FROM base AS build

# Disable CGO so we can run without glibc
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=linux go build -o /coredns-grpc

# Dev build Stage
FROM base AS dev

WORKDIR /app

# This is here to make sure we have a build cache for dev builds in the container.
RUN --mount=type=cache,target=/root/.cache/go-build go mod download

RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=linux go build -o /app/coredns-grpc

EXPOSE 8080
EXPOSE 8082

# ENTRYPOINT ["/start.sh", "/app/coredns-grpc"]
ENTRYPOINT ["/app/coredns-grpc"]

FROM gcr.io/distroless/static-debian12:nonroot AS release

WORKDIR /app

COPY --from=build /coredns-grpc /usr/local/bin/coredns-grpc

EXPOSE 8080
EXPOSE 8082

ENV ENVIRONMENT=production

# This is needed to run as nonroot
USER nonroot:nonroot

ENTRYPOINT ["coredns-grpc"]


