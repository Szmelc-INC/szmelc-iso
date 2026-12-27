# SzmelcISO — archiso toolkit. `make` or `make help` lists targets.
#
# Prefer the `szmelc-iso` command (same targets, plus diagnostics and a TUI);
# this Makefile is the build layer it drives.
#
# Config selection (in order of precedence):
#   make CONFIG=path/to/szmelc.toml build
#   make CONFIG=path/to/config.d/   build
# Default: examples/base/szmelc.toml
#
# Other knobs: PROJECT= WORK= OUT= PROFILE_DIR= UEFI=1 QEMU_TIMEOUT=300

SHELL       := /usr/bin/env bash
ROOT        := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))
export ROOT

CONFIG      ?= $(ROOT)/examples/base/szmelc.toml
PROJECT     ?=
export CONFIG PROJECT

LIB         := $(ROOT)/lib

# The single binary (engine + CLI + TUI). In a dev checkout it is built on
# demand; an installed toolkit (no go.mod) uses the one on PATH or the one the
# caller passes in SZMELC_BIN.
ifeq ($(wildcard $(ROOT)/go.mod),)
SZMELC_BIN  ?= $(shell command -v szmelc-iso)
BIN_DEP     :=
else
SZMELC_BIN  ?= $(ROOT)/build/szmelc-iso
BIN_DEP     := $(SZMELC_BIN)
GO_SRC      := $(shell find $(ROOT)/cmd $(ROOT)/internal $(ROOT)/docs -type f 2>/dev/null) $(ROOT)/go.mod
endif
export SZMELC_BIN

.DEFAULT_GOAL := help

##@ General
.PHONY: help
help: ## Show this help
	@awk 'BEGIN{FS=":.*##"; print "SzmelcISO targets:\n"} \
	     /^[a-zA-Z0-9_-]+:.*##/ {printf "  \033[1;36m%-14s\033[0m %s\n", $$1, $$2} \
	     /^##@/ {printf "\n\033[1m%s\033[0m\n", substr($$0,5)}' $(MAKEFILE_LIST)
	@echo
	@echo "  active config: $(CONFIG)"

##@ Build
$(ROOT)/build/szmelc-iso: $(GO_SRC) ## (internal) build the szmelc-iso binary
	@cd $(ROOT) && go build -trimpath -ldflags "-X main.version=$$(git describe --tags --always --dirty 2>/dev/null || echo dev)" -o build/szmelc-iso ./cmd/szmelc-iso

.PHONY: bin
bin: $(BIN_DEP) ## Build the szmelc-iso binary (engine + CLI + TUI)

.PHONY: build
build: $(BIN_DEP) ## Build rootfs + ISO from the active config
	@source $(LIB)/build.sh && szmelc_build all

.PHONY: build-fs
build-fs: $(BIN_DEP) ## Build only the root filesystem artifact
	@source $(LIB)/build.sh && szmelc_build fs

.PHONY: build-iso
build-iso: $(BIN_DEP) ## Build the ISO (assumes profile already assembled)
	@source $(LIB)/build.sh && szmelc_build iso

.PHONY: profile
profile: $(BIN_DEP) ## Assemble profile/ from the config without building
	@source $(LIB)/profile.sh && build_profile

.PHONY: test
test: $(BIN_DEP) ## Boot the latest ISO in headless QEMU and check for a login prompt
	@source $(LIB)/test.sh && szmelc_test

##@ Interactive
.PHONY: tui
tui: $(BIN_DEP) ## Open the interactive TUI (menu, editors, jobs, docs)
	@$(SZMELC_BIN) tui --share "$(ROOT)" --config "$(CONFIG)"

##@ Config
.PHONY: validate
validate: $(BIN_DEP) ## Run the validation engine over the active config
	@$(SZMELC_BIN) engine validate "$(CONFIG)"

.PHONY: config-merge
config-merge: $(BIN_DEP) ## Collapse a config.d/ dir into one TOML doc [OUTFILE=<file>]
	@$(SZMELC_BIN) engine merge "$(CONFIG)" $(if $(OUTFILE),-o "$(OUTFILE)",)

.PHONY: config-split
config-split: $(BIN_DEP) ## Explode one TOML file into per-section files [OUTDIR=<dir>]
	@$(SZMELC_BIN) engine split "$(CONFIG)" "$(or $(OUTDIR),$(dir $(CONFIG))config.d)"

.PHONY: outline
outline: $(BIN_DEP) ## Print the TUI's row model (value, level, file:line) as JSON
	@$(SZMELC_BIN) engine outline "$(CONFIG)"

.PHONY: resolve
resolve: $(BIN_DEP) ## Print the merged config as JSON
	@$(SZMELC_BIN) engine resolve "$(CONFIG)"

.PHONY: check
check: $(BIN_DEP) ## Run the whole test suite (Go, engine, actions)
	@cd $(ROOT) && go vet ./... && go test ./...
	@echo
	@bash $(ROOT)/tests/merge_test.sh
	@echo
	@bash $(ROOT)/tests/actions_test.sh

.PHONY: szmelcinstall
szmelcinstall: $(ROOT)/build/szmelc-iso ## Generate a validated szmelc.toml from wizard answers [ANSWERS=<file>]
	@tmp="$$(mktemp)"; trap 'rm -f "$$tmp"' EXIT; \
	  install/genconfig.sh --output "$$tmp" "$(or $(ANSWERS),$(ROOT)/install/answers.example.txt)" \
	  && $(SZMELC_BIN) validate -c "$$tmp"

##@ squashfs
.PHONY: squash
squash: ## mksquashfs SRC=<dir> [SFS=<out>]
	@source $(LIB)/squashfs.sh && szmelc_squash "$(SRC)" "$(SFS)"

.PHONY: unsquash
unsquash: ## unsquashfs SFS=<img> [DEST=<dir>]
	@source $(LIB)/squashfs.sh && szmelc_unsquash "$(SFS)" "$(DEST)"

.PHONY: fold
fold: ## Unpack SFS=<img> [SUB=<path>] into overlay/
	@source $(LIB)/squashfs.sh && szmelc_fold_squashfs "$(SFS)" "$(SUB)"

##@ Housekeeping
.PHONY: info
info: $(BIN_DEP) ## Consolidated report: config, paths, sizes, last ISO
	@source $(LIB)/info.sh && szmelc_info

.PHONY: clean
clean: $(BIN_DEP) ## Remove work/ (build scratch) and profile/
	@source $(LIB)/common.sh && szmelc_clean

.PHONY: distclean
distclean: $(BIN_DEP) ## clean + remove out/ and build caches
	@source $(LIB)/common.sh && szmelc_clean dist

##@ Packaging
PREFIX  ?= /usr
DESTDIR ?=

.PHONY: install
install: $(BIN_DEP) ## Install binary, toolkit, docs, completions [DESTDIR= PREFIX=/usr]
	@bash $(ROOT)/scripts/install.sh "$(DESTDIR)" "$(PREFIX)" "$(SZMELC_BIN)"
