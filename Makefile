.PHONY: build run test sqlc migrate-up migrate-down migrate-version docker-up docker-down

build:
	go build -o bin/rukuno-api ./cmd/api
	go build -o bin/rukuno-migrate ./cmd/migrate

run:
	go run ./cmd/api

test:
	go test -race -v ./...

sqlc:
	sqlc generate

migrate-up:
	go run ./cmd/migrate up

migrate-down:
	go run ./cmd/migrate down

migrate-version:
	go run ./cmd/migrate version

docker-up:
	docker compose up --build

docker-down:
	docker compose down
