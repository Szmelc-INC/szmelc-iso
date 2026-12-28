# Development shortcuts. Users only need the szmelc-iso binary.
PREFIX  ?= /usr/local
DESTDIR ?=
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
BIN     := build/szmelc-iso

.PHONY: help build check test race lint install clean
help: ## Show this help
	@awk -F':.*## ' '/^[a-z]+:.*## /{printf "  %-9s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build build/szmelc-iso
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$(VERSION)" -o $(BIN) ./cmd/szmelc-iso

check: lint test build ## Everything a pull request must pass
	@set -e; for t in examples/*/; do case $$t in *broken-red*) ! $(BIN) --no-color -C $$t validate >/dev/null;; *) SZMELC_NO_PKGCHECK=1 $(BIN) --no-color -C $$t validate >/dev/null;; esac; done; echo "examples ok"
	@set -e; for c in $$($(BIN) --no-color --help | awk '/^  [a-z]+  /{print $$1}'); do $(BIN) --no-color $$c --help >/dev/null; done; echo "command help ok"

test: ## Run the tests
	go test ./...

race: ## Run the tests with the race detector
	go test -race ./...

lint: ## gofmt, go vet, shell syntax
	@test -z "$$(gofmt -l cmd internal docs *.go)" || { gofmt -l cmd internal docs *.go; exit 1; }
	@if [ -d .git ] || [ -f .git ]; then x=$$(git ls-files --others --ignored --exclude-standard cmd internal docs examples packaging | grep -vE '/(work|out|\.build-cache|src|pkg)/|\.pkg\.tar'); \
	  test -z "$$x" || { echo "sources hidden by .gitignore:"; echo "$$x"; exit 1; }; fi
	go vet ./...
	sh -n internal/build/live/init
	sh -n internal/build/live/szmelcinstall
	@if command -v actionlint >/dev/null; then actionlint; fi

install: ## Install binary, completions, docs, icon [DESTDIR= PREFIX=]
	@test -x $(BIN) || $(MAKE) build
	bash packaging/install.sh "$(DESTDIR)" "$(PREFIX)" "$(BIN)"

clean: ## Remove build/
	rm -f $(BIN)
