.PHONY: build run fmt vet lint test vulncheck

DEV_JWT_SECRET ?= optikk-local-development-secret-change-before-deploy

build:
	go build -v -o bin/query ./cmd/query

run:
	OPTIKK_AUTH_JWT_SECRET="$${OPTIKK_AUTH_JWT_SECRET:-$(DEV_JWT_SECRET)}" \
	go run ./cmd/query

fmt:
	golangci-lint fmt ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

test:
	go test -race ./...

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...
