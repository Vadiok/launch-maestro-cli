.PHONY: build test lint fmt vet tidy clean install run help coverage cross-build docker-build

BINARY_NAME=launch-maestro-cli
BUILD_DIR=./bin
DIST_DIR=./dist
MAIN_PATH=./cmd/launch-maestro-cli

PLATFORMS = linux/amd64 linux/arm64 darwin/amd64 windows/amd64

default: help

help:
	@echo "Available commands:"
	@echo "  make build        - Build binary"
	@echo "  make test         - Run tests"
	@echo "  make lint         - Run golangci-lint"
	@echo "  make fmt          - Format code (gofmt + goimports)"
	@echo "  make vet          - Run go vet"
	@echo "  make tidy         - go mod tidy"
	@echo "  make clean        - Remove binaries"
	@echo "  make install      - Install to GOPATH/bin"
	@echo "  make run ARGS=\"config.yaml\" - Run with config"
	@echo "  make coverage     - Run tests with coverage report"
	@echo "  make cross-build  - Cross-build for multiple platforms"
	@echo "  make docker-build - Build Docker image"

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

coverage:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
	@echo "HTML report: go tool cover -html=coverage.out"

cross-build:
	@for platform in $(PLATFORMS); do \
		goos=$${platform%%/*}; \
		goarch=$${platform##*/}; \
		ext=""; \
		if [ "$$goos" = "windows" ]; then ext=".exe"; fi; \
		echo "building $(BINARY_NAME) for $$goos/$$goarch..."; \
		GOOS=$$goos GOARCH=$$goarch CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$(BUILD_DIR)/$(BINARY_NAME)-$$goos-$$goarch$$ext" $(MAIN_PATH); \
	done

docker-build:
	docker build -t $(BINARY_NAME) .

clean:
	rm -rf $(BUILD_DIR) $(DIST_DIR)
	rm -f coverage.out

install: build
	cp $(BUILD_DIR)/$(BINARY_NAME) $(shell go env GOPATH)/bin/

run: build
	$(BUILD_DIR)/$(BINARY_NAME) $(ARGS)