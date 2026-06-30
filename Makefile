BINARY_NAME=submitqueue
BUILD_DIR=bin
VERSION=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS=-ldflags "-X main.version=$(VERSION)"

.PHONY: all build test lint clean docker run migrate

all: build

build:
	go build $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/submitqueue
	go build $(LDFLAGS) -o $(BUILD_DIR)/sqctl ./cmd/sqctl
	go build $(LDFLAGS) -o $(BUILD_DIR)/model-trainer ./cmd/model-trainer

test:
	go test -race -count=1 ./...

test-coverage:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

lint:
	golangci-lint run ./...

clean:
	rm -rf $(BUILD_DIR) coverage.out coverage.html

docker:
	docker build -t $(BINARY_NAME):$(VERSION) -f docker/Dockerfile .

run:
	go run ./cmd/submitqueue

dev:
	docker compose -f docker/docker-compose.yml up -d
	@echo "Waiting for postgres..."
	@sleep 2
	$(MAKE) migrate
	go run ./cmd/submitqueue

dev-down:
	docker compose -f docker/docker-compose.yml down -v

migrate:
	go run ./cmd/submitqueue -migrate

fmt:
	go fmt ./...
	goimports -w .
