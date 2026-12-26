GO ?= go
BINARY ?= cerne
GOFILES := $(shell git ls-files '*.go')

GOBIN_VALUE := $(shell $(GO) env GOBIN)
GOPATH_VALUE := $(shell $(GO) env GOPATH)
INSTALL_DIR := $(if $(GOBIN_VALUE),$(GOBIN_VALUE),$(GOPATH_VALUE)/bin)

.PHONY: build install-local try test test-fresh vet fmt check install-path

build:
	$(GO) build -o $(BINARY) ./cmd/cerne

install-local:
	$(GO) install ./cmd/cerne
	@printf 'installed: %s/%s\n' '$(INSTALL_DIR)' '$(BINARY)'
	@found="$$(command -v $(BINARY))"; if [ "$$found" != "$(INSTALL_DIR)/$(BINARY)" ]; then \
		printf 'warning: your shell runs %s, not this build. Add to ~/.bashrc: export PATH="%s:$$PATH"\n' "$${found:-nothing}" '$(INSTALL_DIR)'; \
	fi

# try installs this build and opens the agent in a fresh copy of the repo: make try ARGS="--role ceo"
TRY_DIR ?= /tmp/cerne-copy
ARGS ?= --role assistant
try: install-local
	rm -rf '$(TRY_DIR)' && git clone -q '$(CURDIR)' '$(TRY_DIR)'
	cd '$(TRY_DIR)' && '$(INSTALL_DIR)/$(BINARY)' agent $(ARGS)

test:
	$(GO) test ./...

test-fresh:
	$(GO) test -count=1 ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w $(GOFILES)

check: test vet

install-path:
	@printf '%s/%s\n' '$(INSTALL_DIR)' '$(BINARY)'
