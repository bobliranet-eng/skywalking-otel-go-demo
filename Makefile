.PHONY: help build run test test-cover test-bench clean docker-up docker-down docker-logs

help:
	@echo "Available commands:"
	@echo "  make build        - Build the binary"
	@echo "  make run          - Run the application"
	@echo "  make test         - Run tests"
	@echo "  make test-cover   - Run tests with coverage"
	@echo "  make test-bench   - Run benchmarks"
	@echo "  make clean        - Clean build artifacts"
	@echo "  make docker-up    - Start Docker stack"
	@echo "  make docker-down  - Stop Docker stack"
	@echo "  make docker-logs  - View Docker logs"
	@echo "  make tidy         - Tidy go modules"

build:
	go build -o otel-demo .

run:
	go run .

test:
	go test -v ./...

test-cover:
	go test -v -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

test-bench:
	go test -bench=. -benchmem ./...

clean:
	rm -f otel-demo coverage.out coverage.html
	go clean

docker-up:
	docker-compose up -d

docker-down:
	docker-compose down -v

docker-logs:
	docker-compose logs -f

tidy:
	go mod tidy
