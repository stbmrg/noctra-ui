VERSION ?= 0.11.1
GO ?= go
MODULE := github.com/stbmrg/noctra-ui
LDFLAGS := -s -w -X $(MODULE)/internal/config.Version=$(VERSION)

.PHONY: all build build-node build-linux dist vet test fmt clean

all: build

build: build-node
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/noctra-ui ./cmd/noctra-ui

build-node:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/noctra-node ./cmd/noctra-node

build-linux:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/noctra-ui-linux-amd64 ./cmd/noctra-ui
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/noctra-ui-linux-arm64 ./cmd/noctra-ui
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/noctra-node-linux-amd64 ./cmd/noctra-node
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/noctra-node-linux-arm64 ./cmd/noctra-node

dist: build-linux
	rm -rf dist/v$(VERSION)
	mkdir -p dist/v$(VERSION)/amd64 dist/v$(VERSION)/arm64
	cp build/noctra-ui-linux-amd64 dist/v$(VERSION)/amd64/noctra-ui
	cp build/noctra-ui-linux-arm64 dist/v$(VERSION)/arm64/noctra-ui
	cp build/noctra-node-linux-amd64 dist/v$(VERSION)/amd64/noctra-node
	cp build/noctra-node-linux-arm64 dist/v$(VERSION)/arm64/noctra-node
	if command -v bsdtar >/dev/null 2>&1; then \
		bsdtar --no-xattrs -czf dist/v$(VERSION)/noctra-ui-linux-amd64.tar.gz -C dist/v$(VERSION)/amd64 noctra-ui noctra-node; \
		bsdtar --no-xattrs -czf dist/v$(VERSION)/noctra-ui-linux-arm64.tar.gz -C dist/v$(VERSION)/arm64 noctra-ui noctra-node; \
	else \
		tar -czf dist/v$(VERSION)/noctra-ui-linux-amd64.tar.gz -C dist/v$(VERSION)/amd64 noctra-ui noctra-node; \
		tar -czf dist/v$(VERSION)/noctra-ui-linux-arm64.tar.gz -C dist/v$(VERSION)/arm64 noctra-ui noctra-node; \
	fi
	rm -rf dist/v$(VERSION)/amd64 dist/v$(VERSION)/arm64
	cd dist/v$(VERSION) && for f in *.tar.gz; do \
		if command -v sha256sum >/dev/null 2>&1; then sha256sum "$$f" > "$$f.sha256"; \
		else shasum -a 256 "$$f" > "$$f.sha256"; fi; \
	done


vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './build/*')

clean:
	rm -rf build
