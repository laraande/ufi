# Common tasks. CI runs the same go commands directly (.github/workflows/ci.yml).

ENV_FILE ?= .env.tpl

.PHONY: help build install test lint docs golden tidy check run

help: ## Show this help
	@grep -E '^[a-z]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  %-8s %s\n", $$1, $$2}'

build: ## Build ./ufi
	go build -o ufi ./cmd/ufi

install: ## Install ufi into $(go env GOPATH)/bin
	go install ./cmd/ufi

test: ## Run tests with the race detector
	go test -race ./...

lint: ## Run golangci-lint
	golangci-lint run

docs: ## Regenerate docs/cli from the commands' --help
	go run ./internal/tools/gendocs

golden: ## Accept changed table output (golden files)
	go test ./internal/cli -update

tidy: ## Tidy go.mod and go.sum
	go mod tidy

check: tidy test lint ## Everything CI checks
	go vet ./...
	git diff --exit-code go.mod go.sum

run: ## Run against the gateway: make run ARGS="devices --json"
	op run --env-file=$(ENV_FILE) -- go run ./cmd/ufi $(ARGS)
