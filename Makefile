.PHONY: build test lint fmt vet tidy clean install run help

BINARY_NAME=launch-maestro-cli
BUILD_DIR=./bin
MAIN_PATH=./cmd/launch-maestro-cli

default: help

help:
	@echo "Available commands:"
	@echo "  make build    - Build binary"
	@echo "  make test     - Run tests"
	@echo "  make lint     - Run golangci-lint"
	@echo "  make fmt      - Format code (gofmt + goimports)"
	@echo "  make vet      - Run go vet"
	@echo "  make tidy     - go mod tidy"
	@echo "  make clean    - Remove binaries"
	@echo "  make install  - Install to GOPATH/bin"
	@echo "  make run ARGS=\"config.yaml\" - Run with config"

VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

build:
	@mkdir -p $(BUILD_DIR)
	go build -trimpath -ldflags="-s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)" -o $(BUILD_DIR)/$(BINARY_NAME) $(MAIN_PATH)

upx: build
	upx --best $(BUILD_DIR)/$(BINARY_NAME)

test:
	go test -v -race -coverprofile=coverage.out ./...

lint:
	golangci-lint run ./...

fmt:
	gofmt -w .
	goimports -w .

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf $(BUILD_DIR)
	rm -f coverage.out

install: build
	cp $(BUILD_DIR)/$(BINARY_NAME) $(shell go env GOPATH)/bin/

run: build
	$(BUILD_DIR)/$(BINARY_NAME) $(ARGS)