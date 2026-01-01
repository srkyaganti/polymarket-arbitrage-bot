.PHONY: help generate build clean install-tools test run

# Default target
help:
	@echo "Available targets:"
	@echo "  make install-tools  - Install required code generation tools"
	@echo "  make generate       - Generate code (easyjson, contracts)"
	@echo "  make build          - Build the binary"
	@echo "  make clean          - Remove generated files and binaries"
	@echo "  make test           - Run tests"
	@echo "  make run            - Build and run the application"

# Install required tools for code generation
install-tools:
	@echo "Installing easyjson..."
	go install github.com/mailru/easyjson/...@latest
	@echo "Installing abigen (for contract bindings)..."
	go install github.com/ethereum/go-ethereum/cmd/abigen@latest
	@echo "Tools installed successfully"

# Generate all code (easyjson serialization and contract bindings)
generate:
	@echo "Generating easyjson code..."
	go generate ./...
	@echo "Generating contract bindings..."
	abigen --abi=abi/CTF.json --pkg=contracts --type=ConditionalTokens --out=internal/contracts/ctf.go
	abigen --abi=abi/ERC20.json --pkg=contracts --type=ERC20 --out=internal/contracts/erc20.go
	@echo "Code generation complete"

# Build the application
build: generate
	@echo "Building arbitrage bot..."
	CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/arbitrage-bot ./cmd/main.go
	@echo "Build complete: bin/arbitrage-bot"

# Build for production (Linux AMD64)
build-prod: generate
	@echo "Building for production (Linux AMD64)..."
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o bin/arbitrage-bot ./cmd/main.go
	@echo "Production build complete: bin/arbitrage-bot"

# Clean generated files and binaries
clean:
	@echo "Cleaning generated files and binaries..."
	rm -f internal/models/*_easyjson.go
	rm -rf bin/
	@echo "Clean complete"

# Run tests
test:
	@echo "Running tests..."
	go test -v ./...

# Build and run
run: build
	@echo "Starting arbitrage bot..."
	./bin/arbitrage-bot

# Format code
fmt:
	@echo "Formatting code..."
	go fmt ./...
	@echo "Format complete"

# Run linter
lint:
	@echo "Running golangci-lint..."
	golangci-lint run
	@echo "Lint complete"

# Tidy dependencies
tidy:
	@echo "Tidying dependencies..."
	go mod tidy
	@echo "Tidy complete"
