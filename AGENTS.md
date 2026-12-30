# Build & Test Commands for AI Agents
#
# Human-facing build/test narrative: docs/development.md
# Keep this file aligned with go.mod / real CI commands.
# Hosted CI: .github/workflows/ci.yml (lint-and-test + footprint).

# Build
go build ./...
go build ./cmd/beartd/
go build ./cmd/beart/
go build ./cmd/beart-mcp/
go build ./cmd/beart-server/
cargo build
cargo build --release

# Test
go test ./... -count=1 -timeout 120s
go test -v ./internal/core/ -count=1 -timeout 60s
cargo test

# Run benchmarks (performance budgets)
go test -bench . -benchmem -count=5 ./internal/core/
go test ./internal/core/ -run TestPerfBudgets -count=1 -timeout 120s

# Footprint checks (binary size hard gate; RSS + TUI cold start warn by default)
./scripts/ci/footprint.sh
# Make RSS and TUI timing fail the run:
# FOOTPRINT_STRICT=1 ./scripts/ci/footprint.sh

# Lint
gofmt -l .
go vet ./...
staticcheck ./...
gosec -quiet -exclude=G115 ./...
govulncheck ./...
cargo fmt --check
cargo clippy -- -D warnings

# Security scanning
govulncheck ./...

# Fuzz testing (time-bounded)
go test -fuzz=FuzzCycleDetection -fuzztime=30s ./internal/core/
go test -fuzz=FuzzFraming -fuzztime=30s ./internal/ipc/
go test -fuzz=FuzzAuditChain -fuzztime=30s ./internal/core/

# Load testing (build tag: load)
go test -tags=load -count=1 -timeout=15m ./test/ -v

# Cross-compilation (static binaries)
GOFLAGS=-trimpath GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags='-s -w' ./cmd/beartd/
GOFLAGS=-trimpath GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags='-s -w' ./cmd/beartd/

# Reproducible build check
GOFLAGS="-trimpath" GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags='-s -w' -o /tmp/beartd-v1 ./cmd/beartd/
GOFLAGS="-trimpath" GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags='-s -w' -o /tmp/beartd-v2 ./cmd/beartd/
sha256sum /tmp/beartd-v1 /tmp/beartd-v2

# Run daemon (local dev)
go run ./cmd/beartd/ daemon

# Run CLI
go run ./cmd/beart/ init
go run ./cmd/beart/ status
