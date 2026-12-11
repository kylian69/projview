VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all lint test build web check

all: check build

lint:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go vet ./...
	golangci-lint run ./...

test:
	go test -race ./...

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/projview-server ./server/cmd/projview-server
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/projview ./client/cmd/projview

web:
	cd web && npm ci && npm run lint && npm run format:check && npm test && npm run build

check: lint test web
