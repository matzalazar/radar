BINARY  = radar
CMD     = ./cmd/radar
VERSION = $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS = -ldflags "-X main.version=$(VERSION)"

.PHONY: build test vet lint clean install

build:
	go build $(LDFLAGS) -o $(BINARY) $(CMD)

test:
	go test ./...

vet:
	go vet ./...

lint:
	golangci-lint run ./...

clean:
	rm -f $(BINARY)
	rm -f coverage.out

install:
	go install $(LDFLAGS) $(CMD)

coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out
