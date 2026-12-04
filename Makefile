VERSION ?= 0.1.0
GO ?= go
MODULE := github.com/stbmrg/mieru-panel
LDFLAGS := -s -w -X $(MODULE)/internal/config.Version=$(VERSION)

.PHONY: all build build-linux vet test fmt clean

all: build

build:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/mieru-panel ./cmd/mieru-panel

build-linux:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/mieru-panel-linux-amd64 ./cmd/mieru-panel
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/mieru-panel-linux-arm64 ./cmd/mieru-panel

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './build/*')

clean:
	rm -rf build
