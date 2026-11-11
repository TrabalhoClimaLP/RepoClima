.PHONY: backend frontend install build test check

backend:
	cd backend && go run .

frontend:
	cd frontend && npm run dev

install:
	cd frontend && npm ci

build:
	cd frontend && npm run build
	cd backend && go build -o bin/repoclima .

test:
	cd backend && go test -race ./...
	cd frontend && npm test

check:
	cd backend && go vet ./...
	cd backend && go test -race ./...
	cd frontend && npm test
	cd frontend && npm run build
