BINARY := deerngo-bot

.PHONY: all build test test-integration vet fmt run clean docker-build docker-up docker-down migrate-up migrate-down

all: test build

build:
	go build -trimpath -o bin/$(BINARY) ./cmd/server

test:
	go test ./...

test-integration:
	@test -n "$(DEERNGO_TEST_DATABASE_URL)" || (echo "DEERNGO_TEST_DATABASE_URL is required for integration tests" >&2; exit 1)
	DEERNGO_TEST_DATABASE_URL="$(DEERNGO_TEST_DATABASE_URL)" go test ./internal/repository ./internal/server -count=1 -v

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

run:
	go run ./cmd/server

clean:
	rm -rf bin

docker-build:
	docker build -t $(BINARY):local .

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

migrate-up:
	migrate -path migrations -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path migrations -database "$(DATABASE_URL)" down 1


