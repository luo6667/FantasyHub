.PHONY: help server-dev web-dev

help:
	@echo "Fantasy Hub local workspace (Docker/DB setup deferred to Mac)"
	@echo "  make server-dev   - Run Go server locally (after Mac setup)"
	@echo "  make web-dev      - Run Vue3 Vite dev server"

server-dev:
	cd server && go run ./cmd/server

web-dev:
	cd web && pnpm dev
