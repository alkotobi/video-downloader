GO ?= go
BIN := bin/mdl
FORMATTER := $(shell command -v gofumpt 2>/dev/null || command -v gofmt)

.PHONY: all build test test-race vet lint check check-size check-imports check-names scan-secrets check-coverage cover fmt clean new-extractor

all: check build

build:
	CGO_ENABLED=0 $(GO) build -o $(BIN) ./cmd/mdl

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

vet:
	$(GO) vet ./...

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; else echo "golangci-lint not installed; see .golangci.yml"; fi

fmt:
	$(FORMATTER) -w .

cover:
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out

check-size:
	bash scripts/check_size.sh

check-imports:
	bash scripts/check_imports.sh

check-names:
	bash scripts/check_names.sh

scan-secrets:
	bash scripts/scan_secrets.sh

check-coverage:
	bash scripts/check_coverage.sh

check: fmt-check vet lint check-size check-imports check-names scan-secrets test-race check-coverage vuln build

fmt-check:
	@test -z "$$($(FORMATTER) -l .)" || { echo "unformatted files:"; $(FORMATTER) -l .; exit 1; }

vuln:
	@if command -v govulncheck >/dev/null 2>&1; then govulncheck ./...; else echo "govulncheck not installed; skipped"; fi

new-extractor:
	bash scripts/new_extractor.sh $(NAME)

clean:
	rm -rf bin coverage.out
