.PHONY: run build test check fmt

run:
	go run ./cmd/repoclima

build:
	go build -o bin/repoclima ./cmd/repoclima

test:
	go test -race ./...

check:
	go vet ./...
	go test -race ./...

fmt:
	gofmt -w cmd internal
