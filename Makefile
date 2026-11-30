GO ?= go
GOVULNCHECK ?= govulncheck

.PHONY: all build test vet vuln run clean

all: vet test

build:
	$(GO) build -trimpath -o bin/collector ./cmd/collector

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

# Exits non-zero when reachable vulnerabilities are found.
vuln:
	$(GOVULNCHECK) ./...

run: build
	DD_LITE_JWT_SECRET=$${DD_LITE_JWT_SECRET:-dev-only-secret-0123456789abcdef} ./bin/collector -config collector.example.yaml

clean:
	rm -f bin/collector
