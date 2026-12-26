COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%d\ %H:%M)

MODULE := git.mavoxium.org/Mavotronik/Arona-AI/internal/buildinfo
LDFLAGS = -s -w -X $(MODULE).Commit=$(COMMIT) -X '$(MODULE).Date=$(BUILD_DATE)'
GO_BUILD = CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"

.PHONY: build amd64 amd64-gui clean test
all: amd64

build: amd64

amd64:
	@mkdir -p bin
	GOOS=linux GOARCH=amd64 $(GO_BUILD) -o bin/arona-linux-amd64 ./cmd/arona

amd64-gui:
	@mkdir -p bin
	CGO_ENABLED=1 GOOS=linux GOARCH=amd64 go build -trimpath -tags gui -ldflags "$(LDFLAGS)" -o bin/arona-gui-linux-amd64 ./cmd/arona

test:
	go test ./...

clean:
	rm -rf bin
