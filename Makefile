GO ?= go
BIN ?= bin
CGO_ENABLED ?= 0

.PHONY: all build test smoke dbus-smoke fmt fmt-check vet check clean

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

clean:
	rm -rf bin
