BIN_DIR ?= /usr/local/bin
LDFLAGS  = -X main.version=$$(git describe --tags --always 2>/dev/null || echo dev)

.PHONY: build install test cover check tidy

build:
	go build -ldflags "$(LDFLAGS)" -o docksee .

# Install on this machine: afterwards just run `docksee`
install: build
	sudo install -m 755 docksee $(BIN_DIR)/docksee

test:
	go test -race ./...

cover:
	go test -race -coverprofile=cover.out ./... && go tool cover -func=cover.out | tail -1

# What CI runs: formatting, vet, tests
check:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed on:"; gofmt -l .; exit 1; }
	go vet ./...
	go test ./...

# Update go.mod/go.sum on purpose, not as a side effect of every build
tidy:
	go mod tidy
