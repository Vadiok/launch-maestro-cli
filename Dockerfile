# syntax=docker/dockerfile:1

FROM golang:1.27 AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /bin/launch-maestro-cli ./cmd/launch-maestro-cli

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /bin/launch-maestro-cli /bin/launch-maestro-cli
ENTRYPOINT ["/bin/launch-maestro-cli"]
