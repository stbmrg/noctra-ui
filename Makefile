VERSION ?= 0.1.0
GO ?= go
MODULE := github.com/stbmrg/mieru-panel
LDFLAGS := -s -w -X $(MODULE)/internal/config.Version=$(VERSION)

.PHONY: all build build-linux dist vet test fmt clean

all: build

build:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/mieru-panel ./cmd/mieru-panel

build-linux:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/mieru-panel-linux-amd64 ./cmd/mieru-panel
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/mieru-panel-linux-arm64 ./cmd/mieru-panel

dist: build-linux
	rm -rf dist/v$(VERSION)
	mkdir -p dist/v$(VERSION)/amd64 dist/v$(VERSION)/arm64
	cp build/mieru-panel-linux-amd64 dist/v$(VERSION)/amd64/mieru-panel
	cp build/mieru-panel-linux-arm64 dist/v$(VERSION)/arm64/mieru-panel
	tar -czf dist/v$(VERSION)/mieru-panel-linux-amd64.tar.gz -C dist/v$(VERSION)/amd64 mieru-panel
	tar -czf dist/v$(VERSION)/mieru-panel-linux-arm64.tar.gz -C dist/v$(VERSION)/arm64 mieru-panel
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
