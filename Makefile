COMMIT := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
ifneq ($(shell git status --porcelain 2>/dev/null),)
COMMIT := $(COMMIT)-dirty
endif

MODULE := git.mavoxium.org/Mavotronik/Arona-AI/internal/buildinfo
LDFLAGS := -X $(MODULE).Commit=$(COMMIT) -X $(MODULE).Date=$(DATE)

.PHONY: build
build:
	@echo "commit $(COMMIT)"
	@echo "built $(DATE)"
	go build -ldflags "$(LDFLAGS)" -o arona ./cmd/arona
