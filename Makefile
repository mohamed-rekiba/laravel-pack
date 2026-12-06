# A go run pin keeps golangci-lint out of go.mod, so apps that import this
# module do not inherit its dependencies.
GOLANGCI_LINT ?= go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

.DEFAULT_GOAL := help
.PHONY: help hooks fmt fmt-check vet lint test check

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
