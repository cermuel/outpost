.PHONY: run build format vet tidy check

run:
	go run .

build:
	go build -o bin/shortener .

format:
	go fmt ./...

vet:
	go vet ./...

tidy:
	go mod tidy

check: format vet tidy
	go build ./...

dev:
	air

migrate-status:
	goose -dir migrations postgres "$(DATABASE_URL)" status	