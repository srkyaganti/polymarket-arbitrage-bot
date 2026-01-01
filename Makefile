.PHONY: help generate build clean install-tools test run latency-test latency-test-100

# Default target
help:
	@echo "Available targets:"
	@echo "  make install-tools    - Install required code generation tools"
	@echo "  make generate         - Generate code (easyjson, contracts)"
	@echo "  make build            - Build the binary"
	@echo "  make clean            - Remove generated files and binaries"
	@echo "  make test             - Run tests"
	@echo "  make run              - Build and run the application"
	@echo "  make latency-test     - Build and run latency test (50 samples)"
	@echo "  make latency-test-100 - Build and run latency test (100 samples, for AWS)"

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

# Build latency test tool
build-latency-test:
	@echo "Building latency test tool..."
	go build -o bin/latency-test ./cmd/latency-test
	@echo "Latency test tool built: bin/latency-test"

# Run latency test with 50 samples (default, fast)
latency-test: build-latency-test
	@echo "Running latency test with 50 samples (fast)..."
	@echo "This will collect ~50 samples per endpoint (~2-3 minutes)"
	./bin/latency-test --once --samples 50

# Run latency test with 100 samples (comprehensive, for AWS deployment)
latency-test-100: build-latency-test
	@echo "Running latency test with 100 samples (comprehensive)..."
	@echo "This will collect ~100 samples per endpoint (~5-6 minutes)"
	@echo "Use this on AWS us-east-1 to get detailed metrics"
	./bin/latency-test --once --samples 100
