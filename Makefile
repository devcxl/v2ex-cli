GO ?= go
VERSION ?= 0.1.1
BIN := bin/v2ex

.PHONY: build install test vet fmt dist smoke clean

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

dist:
	./scripts/build-release.sh "$(VERSION)" "$(CURDIR)/dist"

smoke: build
	V2EX_BIN=$(CURDIR)/$(BIN) ./scripts/smoke.sh

clean:
	rm -rf bin dist
