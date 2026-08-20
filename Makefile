include .env
export

MIGRATIONS_DIR := migrations

.PHONY: run build test migrate-up migrate-down migrate-down-all docker-build

run:
	go run ./cmd/server

build:
	go build -o bin/server ./cmd/server

test:
	go test ./...

migrate-up:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL_UNPOOLED)" up

migrate-down:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL_UNPOOLED)" down 1

migrate-down-all:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL_UNPOOLED)" down -all

docker-build:
	docker build -t go-url-shortener .
