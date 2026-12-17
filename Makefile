# Keep the project gates explicit, strict, and shared with CI.
SHELL := /bin/bash

GO ?= go
GOFMT ?= gofmt
LINT := golangci-lint
PKGS ?= ./...
FMT_PATH ?= .
override LINT_PIN := 2.16.0

.DEFAULT_GOAL := check
.NOTPARALLEL:
.PHONY: source fmt pure vet build test race lint lint-pin check help

source:
	@output="$$( "$(GO)" list $(PKGS) )"; status=$$?; \
	if (( status != 0 )); then exit $$status; fi; \
	if [[ -z "$$output" ]]; then echo "source: no Go packages found" >&2; exit 1; fi

fmt:
	@output="$$( "$(GOFMT)" -l $(FMT_PATH) )"; status=$$?; \
	if (( status != 0 )); then exit $$status; fi; \
	if [[ -n "$$output" ]]; then printf 'fmt: files need formatting:\n%s\n' "$$output" >&2; exit 1; fi

pure:
	@probe="$$( CGO_ENABLED=1 WSLENV="$${WSLENV:+$$WSLENV:}CGO_ENABLED" "$(GO)" env CGO_ENABLED )"; status=$$?; \
	if (( status != 0 )); then exit $$status; fi; \
	if [[ "$${probe//[$$'\r'$$'\n']/}" != "1" ]]; then echo "pure: cgo is off, so cgo files cannot be seen" >&2; exit 1; fi; \
	output="$$( CGO_ENABLED=1 WSLENV="$${WSLENV:+$$WSLENV:}CGO_ENABLED" "$(GO)" list -f '{{if .CgoFiles}}{{.ImportPath}}:{{range .CgoFiles}} {{.}}{{end}}{{end}}' $(PKGS) )"; status=$$?; \
	if (( status != 0 )); then exit $$status; fi; \
	if [[ -n "$$output" ]]; then printf 'pure: cgo files found:\n%s\n' "$$output" >&2; exit 1; fi

vet:
	@"$(GO)" vet $(PKGS)

build:
	@CGO_ENABLED=0 WSLENV="$${WSLENV:+$$WSLENV:}CGO_ENABLED" "$(GO)" build $(PKGS)

test:
	@CGO_ENABLED=0 WSLENV="$${WSLENV:+$$WSLENV:}CGO_ENABLED" "$(GO)" test -count=1 $(PKGS)

race:
	@"$(GO)" test -race -count=1 $(PKGS)

lint:
	@output="$$( "$(LINT)" version 2>/dev/null )"; status=$$?; found="<unavailable>"; \
	if [[ "$$output" =~ has[[:space:]]+version[[:space:]]+v?([0-9]+\.[0-9]+\.[0-9]+) ]]; then found="$${BASH_REMATCH[1]}"; fi; \
	if (( status != 0 )) || [[ "$$found" != "$(LINT_PIN)" ]]; then printf 'lint: expected golangci-lint %s, found %s\n' "$(LINT_PIN)" "$$found" >&2; exit 1; fi; \
	"$(LINT)" run

lint-pin:
	@if [[ -z "$(EXPECTED)" ]]; then echo "lint-pin: EXPECTED is required" >&2; exit 1; fi; \
	if [[ "$(EXPECTED)" != "$(LINT_PIN)" ]]; then printf 'lint-pin: expected %s, Makefile pins %s\n' "$(EXPECTED)" "$(LINT_PIN)" >&2; exit 1; fi

check: source fmt pure vet build test lint

help:
	@echo "source    - require at least one Go package"
	@echo "fmt       - check Go formatting"
	@echo "pure      - reject packages containing cgo files"
	@echo "vet       - run go vet"
	@echo "build     - build with cgo disabled"
	@echo "test      - run uncached tests with cgo disabled"
	@echo "race      - run uncached race tests; green only in continuous integration"
	@echo "lint      - verify the linter pin and run it"
	@echo "lint-pin  - compare the linter pin with EXPECTED"
	@echo "check     - run source, fmt, pure, vet, build, test, and lint"
	@echo "help      - list targets; export GO to select the toolchain"
