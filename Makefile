SHELL := /bin/bash

LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p $(LOCALBIN)

# the go version must match the one set in the go.mod file.
GOVERSION ?= go1.27.5

GOLANGCI_LINT = $(LOCALBIN)/golangci-lint
GOLANGCI_LINT_VERSION ?= v2.15.0

MOCKGEN = $(LOCALBIN)/mockgen
MOCKGEN_VERSION ?= v0.6.0

NILAWAY = $(LOCALBIN)/nilaway
# Pinned pseudo-version (go.uber.org/nilaway); bump when adopting newer nilaway fixes.
# v0.0.0-20260318 links golang.org/x/tools v0.36.0, whose SSA builder panics
# on Go 1.27 (unexpected *ast.KeyValueExpr). This pin uses x/tools v0.50.0.
NILAWAY_VERSION ?= v0.0.0-20260918162853-acb8859b9031
NILAWAY_INCLUDE_PKGS ?= go.emeland.io/modelsrv
# Generated code (about half of the module) is not analysed: it is not edited
# by hand and skipping it cuts nilaway's peak memory by roughly 1.2 GiB.
NILAWAY_EXCLUDE_DOCSTRINGS ?= Code generated


.PHONY: build
build: test ## Build the project binary.
	go build -ldflags "-s -w" -o bin/modelsrv ./cmd/modelsrv
	go build -ldflags "-s -w" -o bin/emelandctl ./cmd/emelandctl

.PHONY: generate
generate: $(MOCKGEN)
	GOTOOLCHAIN=$(GOVERSION) go generate ./...

.PHONY: gen
gen: gen-spec ## Regenerate OpenAPI server, client, and pkg/client models (same packages as go:generate directives).
	GOTOOLCHAIN=$(GOVERSION) go generate ./internal/oapi/... ./pkg/client/...

.PHONY: gen-spec
gen-spec: ## Regenerate migrated resource schema blocks in the OpenAPI spec (runs before oapi-codegen). Byte-identical while migrated schemas match; see docs/adr/single-source-resource-fields.md.
	GOTOOLCHAIN=$(GOVERSION) go run ./tools/gen -mode=spec
	
OPENAPI_SPEC ?= api/openapi/EmergingEnterpriseLandscape-0.1.0-oapi-3.0.3.yaml
API_DOCS_VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo dev)

.PHONY: api-docs
api-docs: ## Render the OpenAPI spec to Markdown under dist/apidocs.
	go run ./tools/oapidoc -spec $(OPENAPI_SPEC) -out dist/apidocs -version $(API_DOCS_VERSION)

.PHONY: test
test: generate fmt vet ## Run tests.
	go test $$(go list ./... | grep -v /e2e) -coverprofile cover.out

# Sorted, comma-separated lists of instance/change counts; override to customize the scan,
# e.g. `make test-load-scale LOAD_SCALE_INSTANCE_COUNTS=10,1000,10000`.
LOAD_SCALE_INSTANCE_COUNTS ?= 10,100,1000
LOAD_SCALE_CHANGE_COUNTS ?= 10,100,1000
LOAD_SCALE_REPORT_PATH ?= $(shell pwd)/test/loadscale/load_scale_report.md

.PHONY: test-load-scale
test-load-scale: ## Run the opt-in load/scale memory test (large numbers of resources & changes). Writes a markdown report to LOAD_SCALE_REPORT_PATH.
	LOAD_SCALE_INSTANCE_COUNTS=$(LOAD_SCALE_INSTANCE_COUNTS) \
	LOAD_SCALE_CHANGE_COUNTS=$(LOAD_SCALE_CHANGE_COUNTS) \
	LOAD_SCALE_REPORT_PATH=$(LOAD_SCALE_REPORT_PATH) \
	go test -tags=load_n_scale -run TestLoadScale -v -timeout 60m ./test/loadscale/...

.PHONY: fmt
fmt: ## Run go fmt against code.
	go fmt ./...

.PHONY: vet
vet: ## Run go vet against code.
	go vet ./...


.PHONY: lint
lint: golangci-lint nilaway ## Run golangci-lint and nilaway
	$(GOLANGCI_LINT) run

# Same gates as CI: generated files committed, go fmt clean, vet, golangci-lint,
# nilaway, api-docs render, and unit tests. The diff snapshot ignores edits that
# were already in the tree, and fails only when these commands change it.
.PHONY: precommit
precommit: ## Run the CI checks that gate a change.
	@set -euo pipefail; \
	before=$$(mktemp); after=$$(mktemp); \
	trap 'rm -f "$$before" "$$after"' EXIT; \
	{ git diff; git diff --cached; git status --porcelain; } > "$$before"; \
	$(MAKE) gen generate fmt; \
	{ git diff; git diff --cached; git status --porcelain; } > "$$after"; \
	if ! cmp -s "$$before" "$$after"; then \
		echo "Generated or formatted files are out of date. Run 'make gen generate fmt' and commit the result." >&2; \
		git diff --stat; \
		exit 1; \
	fi
	$(MAKE) vet
	GOMEMLIMIT=2500MiB $(MAKE) lint
	$(MAKE) api-docs API_DOCS_VERSION=ci
	go test $$(go list ./... | grep -v /e2e) -coverprofile cover.out

.PHONY: lint-fix
lint-fix: golangci-lint ## Run golangci-lint linter and perform fixes
	$(GOLANGCI_LINT) run --fix

.PHONY: golangci-lint
golangci-lint: $(GOLANGCI_LINT) ## Download golangci-lint locally if necessary.
$(GOLANGCI_LINT): $(LOCALBIN)
	# v2.x releases use the /v2 module path (see https://golangci-lint.run/welcome/install/#install-from-sources)
	$(call go-install-tool,$(GOLANGCI_LINT),github.com/golangci/golangci-lint/v2/cmd/golangci-lint,$(GOLANGCI_LINT_VERSION))

.PHONY: nilaway
nilaway: $(NILAWAY) ## Run Uber NilAway nilness checks on this module
	$(NILAWAY) -include-pkgs=$(NILAWAY_INCLUDE_PKGS) -exclude-file-docstrings="$(NILAWAY_EXCLUDE_DOCSTRINGS)" ./...

$(NILAWAY): $(LOCALBIN)
	$(call go-install-tool,$(NILAWAY),go.uber.org/nilaway/cmd/nilaway,$(NILAWAY_VERSION))

.PHONY: tools
tools: $(MOCKGEN) $(NILAWAY)
$(MOCKGEN): $(LOCALBIN)
	$(call go-install-tool,$(MOCKGEN),go.uber.org/mock/mockgen,$(MOCKGEN_VERSION))

# go-install-tool will 'go install' any package with custom target and name of binary, if it doesn't exist
# $1 - target path with name of binary
# $2 - package url which can be installed
# $3 - specific version of package
# Cached binary name includes GOVERSION so upgrading Go forces a rebuild (mockgen must match module go version).
define go-install-tool
@[ -f "$(1)-$(3)-$(GOVERSION)" ] || { \
set -e; \
package=$(2)@$(3) ;\
echo "Downloading $${package} (with $(GOVERSION))" ;\
rm -f $(1) $(1)-$(3)-* || true ;\
GOTOOLCHAIN=$(GOVERSION) GOBIN=$(LOCALBIN) go install $${package} ;\
mv $(1) $(1)-$(3)-$(GOVERSION) ;\
} ;\
ln -sf $(1)-$(3)-$(GOVERSION) $(1)
endef
