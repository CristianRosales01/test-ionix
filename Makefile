.PHONY: fmt vet test build run check migrate

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test ./...

build:
	go build -o bin/task-service ./cmd/api

run:
	go run ./cmd/api

check: fmt vet test build

migrate:
	psql "$(DATABASE_URL)" -f migrations/001_init.sql
