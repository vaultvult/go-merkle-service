.PHONY: build run test race bench vet lint cover clean

BINARY := bin/server

build:
	go build -o $(BINARY) ./cmd/server

run:
	go run ./cmd/server

test:
	go test ./...

race:
	go test -race ./...

bench:
	go test -bench=. -benchmem ./...

vet:
	go vet ./...

cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

clean:
	rm -rf bin coverage.out coverage.html
