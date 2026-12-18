COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell date -u +%Y-%m-%d\ %H:%M)

MODULE := git.mavoxium.org/Mavotronik/Arona-AI/internal/buildinfo
LDFLAGS = -s -w -X $(MODULE).Commit=$(COMMIT) -X '$(MODULE).Date=$(BUILD_DATE)'
GO_BUILD = CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"

.PHONY: build amd64 clean
all: amd64

build: amd64

amd64:
	@mkdir -p bin
	GOOS=linux GOARCH=amd64 $(GO_BUILD) -o bin/arona-linux-amd64 ./cmd/arona

clean:
	rm -rf bin
