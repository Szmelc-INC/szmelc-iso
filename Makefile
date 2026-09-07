# SzmelcISO — archiso toolkit. `make` or `make help` lists targets.
#
# Config selection (in order of precedence):
#   make CONFIG=path/to/szmelc.toml build
#   make CONFIG=path/to/config.d/   build
# Default: examples/base/szmelc.toml
#
# Other knobs: WORK= OUT= PROFILE_DIR= UEFI=1 QEMU_TIMEOUT=300

SHELL       := /usr/bin/env bash
ROOT        := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))
export ROOT

CONFIG      ?= $(ROOT)/examples/base/szmelc.toml
export CONFIG

LIB         := $(ROOT)/lib
CFGBIN      := $(ROOT)/bin/szmelc-config/szmelc-config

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
$(CFGBIN): $(wildcard $(ROOT)/bin/szmelc-config/*.go) ## (internal) build the config engine
	@cd $(ROOT)/bin/szmelc-config && GOFLAGS=-mod=mod go build -o szmelc-config .

.PHONY: config-engine
config-engine: $(CFGBIN) ## Build the szmelc-config Go binary

.PHONY: build
build: $(CFGBIN) ## Build rootfs + ISO from the active config
	@source $(LIB)/build.sh && szmelc_build all

.PHONY: build-fs
build-fs: $(CFGBIN) ## Build only the root filesystem artifact
	@source $(LIB)/build.sh && szmelc_build fs

.PHONY: build-iso
build-iso: $(CFGBIN) ## Build the ISO (assumes profile already assembled)
	@source $(LIB)/build.sh && szmelc_build iso

.PHONY: profile
profile: $(CFGBIN) ## Assemble profile/ from the config without building
	@source $(LIB)/profile.sh && build_profile

.PHONY: test
test: ## Boot the latest ISO in headless QEMU and check for a login prompt
	@source $(LIB)/test.sh && szmelc_test

##@ Interactive
TUIBIN := $(ROOT)/tui/szmelc-tui

$(TUIBIN): $(wildcard $(ROOT)/tui/*.go) ## (internal) build the TUI binary
	@cd $(ROOT)/tui && GOFLAGS=-mod=mod go build -o szmelc-tui .

.PHONY: tui
tui: $(CFGBIN) $(TUIBIN) ## Open the interactive config browser / action menu
	@$(TUIBIN) --root "$(ROOT)" --config "$(CONFIG)"

.PHONY: tui-build
tui-build: $(TUIBIN) ## Build the szmelc-tui binary

.PHONY: tui-test
tui-test: $(CFGBIN) ## Run the TUI's headless render/navigation tests
	@cd $(ROOT)/tui && go test ./...

##@ Config
.PHONY: validate
validate: $(CFGBIN) ## Run the validation engine over the active config
	@$(CFGBIN) validate "$(CONFIG)"

.PHONY: config-merge
config-merge: $(CFGBIN) ## Collapse a config.d/ dir into one TOML doc [OUTFILE=<file>]
	@$(CFGBIN) merge "$(CONFIG)" $(if $(OUTFILE),-o "$(OUTFILE)",)

.PHONY: config-split
config-split: $(CFGBIN) ## Explode one TOML file into per-section files [OUTDIR=<dir>]
	@$(CFGBIN) split "$(CONFIG)" "$(or $(OUTDIR),$(ROOT)/config.d)"

.PHONY: outline
outline: $(CFGBIN) ## Print the TUI's row model (value, level, file:line) as JSON
	@$(CFGBIN) outline "$(CONFIG)"

.PHONY: resolve
resolve: $(CFGBIN) ## Print the merged config as JSON
	@$(CFGBIN) resolve "$(CONFIG)"

.PHONY: check
check: $(CFGBIN) $(TUIBIN) ## Run the whole test suite (config, actions, TUI)
	@bash $(ROOT)/tests/merge_test.sh
	@echo
	@bash $(ROOT)/tests/actions_test.sh
	@echo
	@cd $(ROOT)/tui && go test ./...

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
info: $(CFGBIN) ## Consolidated report: config, paths, sizes, last ISO
	@source $(LIB)/info.sh && szmelc_info

.PHONY: clean
clean: ## Remove work/ (build scratch) and profile/
	@source $(LIB)/common.sh && rmrf "$(ROOT)/work" "$(ROOT)/profile" && echo ":: cleaned work/ and profile/"

.PHONY: distclean
distclean: ## clean + remove out/ and build caches
	@source $(LIB)/common.sh && rmrf "$(ROOT)/work" "$(ROOT)/profile" "$(ROOT)/out" "$(ROOT)/.build-cache" "$(CFGBIN)" && echo ":: cleaned work/ out/ profile/ caches"
