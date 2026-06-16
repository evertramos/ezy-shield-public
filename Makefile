.PHONY: build lint test clean

BINARY_DIR := bin
GO         := go
GOFLAGS    := CGO_ENABLED=0

VERSION    := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT     := $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

LDFLAGS := -X main.version=$(VERSION) \
           -X main.commit=$(COMMIT) \
           -X main.buildDate=$(BUILD_DATE)

build:
	$(GOFLAGS) $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY_DIR)/ezyshield ./cmd/ezyshield

lint:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi
	$(GO) vet ./...
	golangci-lint run ./...

test:
	$(GO) test -race -coverprofile=coverage.out -covermode=atomic ./...

clean:
	rm -rf $(BINARY_DIR) coverage.out
