.PHONY: format test build run web compose-up compose-down

format:
	gofmt -w $$(find cmd internal -name '*.go')

test:
	go test ./...

build:
	go build ./cmd/server

run:
	@set -a; if [ -f .env ]; then . ./.env; fi; set +a; go run ./cmd/server

web:
	cd web && npm run dev

compose-up:
	docker compose up --build

compose-down:
	docker compose down
