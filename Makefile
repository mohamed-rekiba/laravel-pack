# A go run pin keeps golangci-lint out of go.mod, so apps that import this
# module do not inherit its dependencies.
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

.DEFAULT_GOAL := help
.PHONY: help hooks fmt fmt-check vet lint test check dist-cli site site-check

help: ## Show the targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

hooks: ## Install the pre-commit and commit-msg hooks
	pre-commit install --hook-type pre-commit --hook-type commit-msg

fmt: ## Format Go code
	gofmt -w .

fmt-check: ## Fail when Go code is not formatted
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

# purego loads the webview libraries at run time, so the Linux and macOS vets
# need no C compiler or WebKit headers.
vet: ## Vet the code for Linux, Windows, and macOS
	CGO_ENABLED=0 GOOS=linux go vet -tags purego ./...
	CGO_ENABLED=0 GOOS=windows go vet ./...
	CGO_ENABLED=0 GOOS=darwin go vet -tags purego ./...

lint: ## Run golangci-lint
	CGO_ENABLED=0 $(GOLANGCI_LINT) run ./...

test: ## Run the tests
	go test ./...

check: fmt-check vet lint test ## Run every check

# Each release ships these files. The CLI needs no CGO, so one computer builds
# every platform. Go stamps the version from the Git tag at HEAD.
CLI_PLATFORMS := linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64

dist-cli: ## Build the CLI for each platform into dist/cli, with SHA256SUMS
	@mkdir -p dist/cli
	@for platform in $(CLI_PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; \
		name=laravel-pack-$$(echo $$os | sed 's/darwin/macos/')-$$arch; \
		if [ $$os = windows ]; then name=$$name.exe; fi; \
		echo "build   dist/cli/$$name"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags="-s -w -buildid=" -o dist/cli/$$name ./cmd/laravel-pack || exit 1; \
		names="$$names $$name"; \
	done; \
	cd dist/cli && sha256sum $$names > SHA256SUMS

# The site is served from GitHub Pages. It holds the install scripts, so the
# install commands do not depend on a branch of the repository.
site: ## Build the site into dist/site, with the diagrams
	@mkdir -p dist/site/diagrams
	cp -R site/. dist/site/
	cp docs/diagrams/*.svg dist/site/diagrams/

site-check: site ## Check the local links of the site
	python3 scripts/check_site.py
