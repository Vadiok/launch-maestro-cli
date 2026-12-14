# syntax=docker/dockerfile:1

FROM golang:1.27 AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# The version information is passed as build arguments, so that the image
# reports the version it was built from instead of "dev".
ARG VERSION=dev
ARG COMMIT=none
ARG DATE=unknown
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.date=${DATE}" -o /bin/launch-maestro-cli ./cmd/launch-maestro-cli

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /bin/launch-maestro-cli /bin/launch-maestro-cli

# The CLI is the entry point of the container: when it exits, the container
# stops and the detached commands it started die with it. Use commands with
# `detach: false` for the ones that must keep running in the container.
ENTRYPOINT ["/bin/launch-maestro-cli"]
