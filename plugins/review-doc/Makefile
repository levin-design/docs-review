# review-doc: the Go presenter.
#
# The plugin's hooks call bin/reviewdoc, so run `make build` once after cloning.
#
#   make build   the binary this machine runs, at bin/reviewdoc
#   make test    go test ./...
#   make vet     go vet ./...
#   make dist    cross-compiled binaries in dist/, one per supported platform
#   make clean   remove bin/ and dist/
#
# The dist recipe is POSIX sh, like the hooks: on Windows run it from Git Bash.

GO        ?= go
GO_DIR    := go
BIN_DIR   := bin
DIST_DIR  := dist
HOST_OS   := $(shell $(GO) env GOOS)
EXE       := $(if $(filter windows,$(HOST_OS)),.exe,)
BIN       := $(BIN_DIR)/reviewdoc$(EXE)

# Nothing here needs cgo, so every target is a static binary.
PLATFORMS := darwin/arm64 darwin/amd64 linux/arm64 linux/amd64 windows/arm64 windows/amd64

.PHONY: all build test vet fmt dist clean

all: build

build:
	@mkdir -p $(BIN_DIR)
	cd $(GO_DIR) && $(GO) build -trimpath -o ../$(BIN) ./cmd/reviewdoc
	@echo "built $(BIN)"

test:
	cd $(GO_DIR) && $(GO) test ./...

vet:
	cd $(GO_DIR) && $(GO) vet ./...

fmt:
	cd $(GO_DIR) && $(GO) fmt ./...

dist:
	@mkdir -p $(DIST_DIR)
	@set -e; for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=; \
		if [ "$$os" = windows ]; then ext=.exe; fi; \
		out=reviewdoc-$$os-$$arch$$ext; \
		echo "building $(DIST_DIR)/$$out"; \
		cd $(GO_DIR) && CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
			$(GO) build -trimpath -ldflags "-s -w" -o ../$(DIST_DIR)/$$out ./cmd/reviewdoc; \
		cd ..; \
	done
	@echo "dist/ holds $(words $(PLATFORMS)) binaries"

clean:
	rm -rf $(BIN_DIR) $(DIST_DIR)
