CONFIG ?= configs/demo.yaml
SCENARIO ?=

ifeq ($(OS),Windows_NT)
EXE := .exe
endif

.PHONY: dev dev-api dev-web build build-api build-web scenario test web-deps

# Live mode: Go API plus the Vite dev server (Vite proxies /api to :8080).
dev: web-deps
	$(MAKE) -j2 dev-api dev-web

dev-api:
	go run ./cmd/sredash -config $(CONFIG)

dev-web:
	cd web && npm run dev

web-deps:
	cd web && npm install

build: build-web build-api

build-web: web-deps
	cd web && npm run build

build-api:
	go build -o bin/sredash$(EXE) ./cmd/sredash

# Serve the built UI for one scenario on http://localhost:8080
#   make scenario SCENARIO=configs/scenarios/checkout-stale-state.yaml
scenario: build
	bin/sredash$(EXE) -config $(CONFIG) -scenario $(SCENARIO) -static web/dist

test:
	go test ./...
	cd web && npm run typecheck
