GO ?= go
BIN ?= bin
DIST ?= dist
CGO_ENABLED ?= 0
NFPM ?= nfpm
VERSION ?= 0.2.0~dev0-1
ARCH ?= $(shell $(GO) env GOARCH)

.PHONY: all build test smoke dbus-smoke fmt fmt-check vet check package package-check clean

all: build

build:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) build -trimpath -o $(BIN)/torall ./cmd/torall
	CGO_ENABLED=$(CGO_ENABLED) $(GO) build -trimpath -o $(BIN)/toralld ./cmd/toralld

test:
	$(GO) test ./...

smoke: build
	./scripts/dryrun-smoke.sh

dbus-smoke: build
	./scripts/dbus-smoke.sh

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './.git/*')

fmt-check:
	@out="$$(gofmt -l $$(find . -name '*.go' -not -path './.git/*'))"; \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	$(GO) vet ./...

check: fmt-check vet test

package: build
	@if [ "$(ARCH)" != "$$($(GO) env GOARCH)" ]; then \
		echo "package: ARCH=$(ARCH) does not match host GOARCH=$$($(GO) env GOARCH)"; \
		echo "arm64 packaging is not supported yet; build on an ARM host or add a cross-build target"; \
		exit 1; \
	fi
	mkdir -p $(DIST)
	VERSION=$(VERSION) ARCH=$(ARCH) $(NFPM) package \
		--config packaging/nfpm.yaml \
		--packager deb \
		--target $(DIST)/torall_$(VERSION)_$(ARCH).deb

package-check: package
	dpkg-deb --info $(DIST)/torall_$(VERSION)_$(ARCH).deb
	dpkg-deb --contents $(DIST)/torall_$(VERSION)_$(ARCH).deb

clean:
	rm -rf bin $(DIST)
