# Contributing

Thanks for helping with Beart. Keep changes focused and easy to review.

## Before you start

1. Read [README.md](README.md) and [docs/README.md](docs/README.md).
2. For code: [docs/development.md](docs/development.md). Build/test cheat sheet for automation: [AGENTS.md](AGENTS.md).
3. Open an issue (or discuss) for large changes before a big PR.

## Development setup

```bash
git clone https://github.com/toman92/beart.git
cd beart
go build ./cmd/beartd ./cmd/beart ./cmd/beart-mcp ./cmd/beart-server
cargo build --release
go test ./... -count=1 -timeout 120s
```

## Pull requests

- One concern per PR when practical
- Include a short “why” in the description
- Run tests that match what you touched
- Do not commit secrets, `deploy/.env`, TLS keys, or `bin/` binaries
- Prefer plain language in docs — explain terms, avoid planning jargon in public guides

## Docs

Public docs live under `docs/` and the root README. Operator files live under `deploy/`.

**`docs/internal/`** holds local planning notes and archives. It is listed in `.gitignore` and is **not** part of the published tree. Do not add public guides there. Do not link planning notes from [docs/README.md](docs/README.md).

## Code of conduct

See [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).

## Security

See [SECURITY.md](SECURITY.md) — do not file public issues for vulnerabilities.
