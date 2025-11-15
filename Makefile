.PHONY: all build clean install

# Default target
all: build

# Build binary
build:
	mkdir -p bin
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -ldflags="-s -w" -o bin/mcp-nutanix .

# Clean artifacts
clean:
	rm -rf bin/

# Install tools
install:
	go install golang.org/x/tools/cmd/goimports@latest

