.PHONY: run test lint db up down

# Load .env if it exists
-include .env
export

run:          ## run the API locally (needs a DB: `make db`)
	go run ./cmd/api

test:
	go test -race ./...

lint:
	go vet ./...
	test -z "$$(gofmt -l .)"

db:           ## start only Postgres in Docker
	docker compose up -d db

up:           ## run API + Postgres in Docker
	docker compose up --build

down:
	docker compose down
