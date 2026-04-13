BINARY    = krakend-local-proxy
BUILD_DIR = dist
GO        = go
GOFLAGS   =

.PHONY: build build-linux build-windows test lint install clean help

## build: compile the binary for the current platform
build:
	$(GO) build $(GOFLAGS) -o $(BINARY) .

## build-linux: cross-compile for Linux amd64
build-linux:
	mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=amd64 $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY)-linux-amd64 .
	GOOS=linux GOARCH=arm64 $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY)-linux-arm64 .

## build-darwin: compile for macOS (both architectures)
build-darwin:
	mkdir -p $(BUILD_DIR)
	GOOS=darwin GOARCH=amd64 $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY)-darwin-amd64 .
	GOOS=darwin GOARCH=arm64 $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY)-darwin-arm64 .

## build-windows: cross-compile for Windows amd64
build-windows:
	mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=amd64 $(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY)-windows-amd64.exe .

## cross-compile: build for all supported platforms
cross-compile: build-linux build-darwin build-windows

## test: run all tests with race detector
test:
	$(GO) test -race -count=1 ./...

## test-verbose: run all tests with verbose output
test-verbose:
	$(GO) test -race -v -count=1 ./...

## lint: run golangci-lint (install if missing: https://golangci-lint.run/usage/install/)
lint:
	golangci-lint run ./...

## install: install the binary to $GOPATH/bin
install:
	$(GO) install .

## clean: remove compiled binaries
clean:
	rm -f $(BINARY)
	rm -rf $(BUILD_DIR)

## help: show this help message
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## //' | column -t -s ':'
