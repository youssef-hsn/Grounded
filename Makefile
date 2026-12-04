-include .env
export

.PHONY: dev test lint generate migrate-up migrate-down migrate-status compose-up compose-down build

dev: compose-up
	go run ./cmd/api

test:
	go test ./...

lint:
	go tool -modfile=tools.mod golangci-lint run

generate:
	go tool -modfile=tools.mod sqlc generate

migrate-up:
	go tool -modfile=tools.mod goose -dir migrations postgres "$$GOOSE_DBSTRING" up

migrate-down:
	go tool -modfile=tools.mod goose -dir migrations postgres "$$GOOSE_DBSTRING" down

migrate-status:
	go tool -modfile=tools.mod goose -dir migrations postgres "$$GOOSE_DBSTRING" status

compose-up:
	docker compose up -d --wait

compose-down:
	docker compose down

build:
	go build -o bin/api ./cmd/api
