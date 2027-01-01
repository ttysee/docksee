BIN_DIR ?= /usr/local/bin
LDFLAGS  = -X main.version=$$(git describe --tags --always 2>/dev/null || echo dev)

.PHONY: build install test cover check integration tidy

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

# Restart, stop, start and clean up on a real Docker (needs Docker; CI runs it).
# It touches only what it made itself: names starting with docksee-it.
integration:
	go test -c -tags integration -o /tmp/docksee-manage.test ./internal/manage
	sudo /tmp/docksee-manage.test -test.run Integration -test.v

# Update go.mod/go.sum on purpose, not as a side effect of every build
tidy:
	go mod tidy
