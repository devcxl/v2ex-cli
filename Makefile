GO ?= go
VERSION ?= 0.1.0
BIN := bin/v2ex

.PHONY: build install test vet fmt smoke clean

build:
	@mkdir -p $(dir $(BIN))
	$(GO) build -ldflags "-X main.version=$(VERSION)" -o $(BIN) ./cmd/v2ex

install:
	$(GO) install -ldflags "-X main.version=$(VERSION)" ./cmd/v2ex

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w cmd internal

smoke: build
	V2EX_BIN=$(CURDIR)/$(BIN) ./scripts/smoke.sh

clean:
	rm -rf bin
