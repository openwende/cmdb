.PHONY: check check-server check-server-pg check-web check-ai test-e2e gen-contract check-contract

check: check-server check-web check-ai

gen-contract:
	cd server && go run ./cmd/gen-contract

check-contract:
	cd server && go run ./cmd/gen-contract --check

check-server:
	cd server && test -z "$$(gofmt -l .)"
	cd server && go vet ./...
	cd server && if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; fi
	cd server && go build ./...
	cd server && go test -race ./...

check-server-pg:
	@test -n "$(TEST_DATABASE_URL)" || (echo "Set TEST_DATABASE_URL (e.g. postgres://cmdb:password@localhost:5432/cmdb?sslmode=disable)" && exit 1)
	cd server && TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -race -v -run TestPostgres ./internal/api/server

check-web:
	cd web && pnpm format:check
	cd web && pnpm lint
	cd web && pnpm typecheck
	cd web && pnpm exec vitest run
	cd web && pnpm build

check-ai:
	cd ai && uv run --frozen ruff check .
	cd ai && uv run --frozen ruff format --check .
	cd ai && uv run --frozen pytest

test-e2e:
	cd web && pnpm test:e2e
