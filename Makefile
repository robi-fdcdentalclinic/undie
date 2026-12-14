.PHONY: up dev migrate-up migrate-down run-server run-web build-server build-scanner build-prod test

DATABASE_URL ?= postgres://undie:undie_dev_password@localhost:5433/undie?sslmode=disable

up:
	docker compose up -d --wait
	$(MAKE) migrate-up
	$(MAKE) dev

dev:
	@bash -c 'trap "kill 0" INT TERM EXIT; \
		(cd backend && DATABASE_URL="$(DATABASE_URL)" sh -c "if command -v air >/dev/null 2>&1; then exec air; else exec go run ./cmd/server; fi") & \
		(cd frontend && pnpm dev) & \
		wait'

migrate-up:
	migrate -path migrations -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path migrations -database "$(DATABASE_URL)" down 1

run-server:
	cd backend && DATABASE_URL="$(DATABASE_URL)" sh -c "if command -v air >/dev/null 2>&1; then exec air; else exec go run ./cmd/server; fi"

run-web:
	cd frontend && pnpm dev

build-server:
	cd backend && go build -o ../bin/undie-server ./cmd/server

build-scanner:
	cd backend && go build -o ../bin/undie-scanner ./cmd/scanner

build-prod:
	cd frontend && pnpm build
	rm -rf backend/internal/ui/dist
	cp -r frontend/dist backend/internal/ui/dist
	cd backend && go build -tags embed_ui -o ../bin/undie-server ./cmd/server
	cd backend && go build -o ../bin/undie-scanner ./cmd/scanner

test:
	cd backend && go test ./...
	cd frontend && pnpm test
