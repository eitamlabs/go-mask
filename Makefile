# Keep the project gates explicit, strict, and shared with CI.
SHELL := /bin/bash

GO ?= go
GOFMT ?=
LINT := golangci-lint
PKGS ?= ./...
override LINT_PIN := 2.8.0
override GO_SRC_TMPL := {{$$d := .Dir}}{{range .GoFiles}}{{printf "%s/%s\n" $$d .}}{{end}}{{range .CgoFiles}}{{printf "%s/%s\n" $$d .}}{{end}}{{range .TestGoFiles}}{{printf "%s/%s\n" $$d .}}{{end}}{{range .XTestGoFiles}}{{printf "%s/%s\n" $$d .}}{{end}}{{range .IgnoredGoFiles}}{{printf "%s/%s\n" $$d .}}{{end}}

.DEFAULT_GOAL := check
.NOTPARALLEL:
.PHONY: source fmt pure vet build test race lint lint-pin check falsify help

fmt pure vet build test race lint: source

source:
	@output="$$( "$(GO)" list $(PKGS) )"; status=$$?; \
	if (( status != 0 )); then exit $$status; fi; \
	if [[ -z "$$output" ]]; then echo "source: no Go packages found" >&2; exit 1; fi

fmt:
	@files="$$( "$(GO)" list -f '$(GO_SRC_TMPL)' $(PKGS) )"; status=$$?; \
	if (( status != 0 )); then exit $$status; fi; \
	if [[ -z "$$files" ]]; then echo "fmt: no Go files found" >&2; exit 1; fi; \
	fmtbin="$(GOFMT)"; \
	if [[ -z "$$fmtbin" ]]; then \
		gobin="$(GO)"; fmtbin=gofmt; \
		if [[ "$$gobin" == */* ]]; then \
			sfx=""; if [[ "$$gobin" == *.exe ]]; then sfx=".exe"; fi; \
			fmtbin="$${gobin%/*}/gofmt$$sfx"; \
		fi; \
	fi; \
	mapfile -t gofiles <<< "$$files"; \
	output="$$( "$$fmtbin" -l "$${gofiles[@]}" )"; status=$$?; \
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
	@output="$$( "$(LINT)" version 2>/dev/null )"; status=$$?; \
	if (( status != 0 )); then printf 'lint: version probe exited %d, expected golangci-lint %s\n' "$$status" "$(LINT_PIN)" >&2; exit 1; fi; \
	versions="$$( grep -Eo 'has version v?[0-9]+\.[0-9]+\.[0-9]+([^0-9.-]|$$)' <<< "$$output" )"; \
	count=0; if [[ -n "$$versions" ]]; then mapfile -t vlines <<< "$$versions"; count=$${#vlines[@]}; fi; \
	if (( count != 1 )); then printf 'lint: expected one version string, found %d\n' "$$count" >&2; exit 1; fi; \
	found="$${vlines[0]#*has version }"; found="$${found#v}"; found="$${found%%[^0-9.]*}"; \
	if [[ "$$found" != "$(LINT_PIN)" ]]; then printf 'lint: expected golangci-lint %s, found %s\n' "$(LINT_PIN)" "$$found" >&2; exit 1; fi; \
	"$(LINT)" run

lint-pin:
	@if [[ -z "$(EXPECTED)" ]]; then echo "lint-pin: EXPECTED is required" >&2; exit 1; fi; \
	if [[ "$(EXPECTED)" != "$(LINT_PIN)" ]]; then printf 'lint-pin: expected %s, Makefile pins %s\n' "$(EXPECTED)" "$(LINT_PIN)" >&2; exit 1; fi

check: source fmt pure vet build test lint

falsify:
	@FALSIFY_PARENT="$(FALSIFY_PARENT)" GO="$(GO)" GOFMT="$(GOFMT)" LINT="$(LINT)" \
		MAKE="$(MAKE)" REPO="$(CURDIR)" bash scripts/falsify

help:
	@echo "source    - require at least one Go package"
	@echo "fmt       - check module Go files; gofmt follows GO unless GOFMT is set"
	@echo "pure      - reject packages containing cgo files"
	@echo "vet       - run go vet"
	@echo "build     - build with cgo disabled"
	@echo "test      - run uncached tests with cgo disabled"
	@echo "race      - run uncached race tests; green only in continuous integration"
	@echo "lint      - check the version the linter reports and run it"
	@echo "lint-pin  - compare the linter pin with EXPECTED"
	@echo "check     - run source, fmt, pure, vet, build, test, and lint"
	@echo "falsify   - run 18 cases over eight gates; race needs a C compiler and Go race mutation"
	@echo "help      - list targets; export GO to select the toolchain"
