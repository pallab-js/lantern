# Lantern developer tasks. Run `make help` for a list.
#
# Go commands intentionally scope to the app and ./internal/... because the
# Wails-generated build/ios and build/android main packages only compile under
# their mobile build tags and would break a bare `./...` on desktop.

GO_PKG := . ./internal/...

.PHONY: help check test lint typecheck frontend-test build dev bindings clean

help:
	@echo "make check        - go vet + go test + frontend typecheck + frontend test"
	@echo "make test         - go test"
	@echo "make lint         - go vet"
	@echo "make typecheck    - frontend tsc --noEmit"
	@echo "make frontend-test- frontend vitest"
	@echo "make bindings     - regenerate Wails TS bindings"
	@echo "make build        - production build (wails3 build)"
	@echo "make dev          - run in dev mode (wails3 dev)"

check: lint test typecheck frontend-test

test:
	go test $(GO_PKG)

lint:
	go vet $(GO_PKG)

typecheck:
	pnpm -C frontend typecheck

frontend-test:
	pnpm -C frontend test

bindings:
	wails3 generate bindings

build:
	wails3 build

dev:
	wails3 dev

clean:
	rm -rf bin frontend/dist frontend/node_modules