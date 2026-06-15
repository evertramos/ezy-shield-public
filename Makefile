.PHONY: build lint test clean

BINARY_DIR := bin
GO         := go
GOFLAGS    := CGO_ENABLED=0

build:
	$(GOFLAGS) $(GO) build -trimpath -o $(BINARY_DIR)/ezyshield ./cmd/ezyshield

lint:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi
	$(GO) vet ./...
	golangci-lint run ./...

test:
	$(GO) test -race -coverprofile=coverage.out -covermode=atomic ./...

clean:
	rm -rf $(BINARY_DIR) coverage.out
