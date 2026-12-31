# Changelog

All notable changes to Beart are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project uses
[Semantic Versioning](https://semver.org/) once it reaches 1.0.

## [0.1.0] — unreleased (pending tag)

First public release. Beart is a local-first issue tracker with a CLI, a terminal UI, and
an MCP server for AI agents. It can also run as a shared `beart-server` over TLS.

### Added

- **Issue list pagination and sorting (CLI).** `beart issue list` accepts `--cursor`,
  `--sort`, and `--order`. `--json` still returns `{items, next_cursor}`; `next_cursor`
  is `null` on the last page. Sort fields match the TUI.
- **Issue list quick filters (CLI).** `beart issue list` accepts `--label`, `--priority`,
  `--iteration`, `--due-soon`, `--overdue`, `--blocked`, and `--mine`, matching the TUI
  and applied in the daemon query.
- **CLI comments and dependencies.** `beart comment list|add` and
  `beart issue dep list|add|remove`. `issue dep add ISSUE --blocked-by OTHER` stores
  OTHER as a blocker of ISSUE. Comment list pages with `next_cursor`.

- **Release pipeline.** Pushing a `v*` tag builds `beart`, `beartd`, `beart-mcp`, and
  `beart-tui` for Linux amd64 and arm64, publishes a `SHA256SUMS` file, and creates a GitHub
  Release. Go binaries are static (`CGO_ENABLED=0`).
- **Installer.** `deploy/install.sh [--no-tui] [VERSION]` downloads the release binaries,
  verifies them against `SHA256SUMS` before installing anything, and installs `beart-tui` by
  default.
- **Connected mode (TUI).** `BEART_REMOTE=tls://host:port` points `beart-tui` at a shared
  `beart-server`. Certificates are checked against the system trust store.
- **Connected mode (server).** `beart-server` with TLS 1.3 only, per-tenant SQLite, and
  per-actor tokens stored as SHA-256 hashes.
- **Users and tokens.** `beart user add|list|revoke|rotate-token` for human users and
  `beart agent add|list|revoke|rotate-token` for agents. Rotation replaces a token, keeps the
  actor and its capabilities, and invalidates the old token immediately.
- **Promotion.** `beart server promote` moves a personal `data.db` into an empty server
  tenant.
- **Agent tooling.** MCP server with 31 tools, including the `delete_*` tools for projects,
  issues, iterations, labels, and comments.
- **Offsite backups (opt-in).** `daemon.backup` RPC and restic/rclone integration.
- **Documentation.** Environment-variable reference, TUI connected-mode guide, a rewritten
  security model covering both local and connected modes, and the install guide.

### Changed

- Install and documentation links point at the `master` branch.
- The license is unchanged (GPL-3.0). The release workflow is the only GitHub Actions workflow
  added in this release.

### Fixed

- `beart-mcp` reconnects after daemon timeouts, restarts, and rollouts.
- Search quotes hyphenated FTS5 tokens.
- Issue assignment can be cleared with `assignee_id: ""`, and empty updates are no-ops.
- The systemd user unit works with the `~/.local/bin` install path, and upgrades replace
  binaries without overwriting running files.

### Security

- Connected mode refuses plaintext listeners and requires TLS 1.3.
- Tokens are stored only as SHA-256 hashes and are shown once at creation or rotation.
- Revoked actors are disabled rather than deleted, so audit history keeps attribution.

### Known limitations

- Release artifacts are not signed, and no SLSA provenance is published. `SHA256SUMS` detects
  corrupted or partial downloads only.
- Tokens do not expire. Revocation and rotation are the only ways to retire one.
- There is no application-level encryption at rest. Use full-disk encryption and protect
  backups.
- Human identity is token-based. There is no SSO, OIDC, or MFA yet.
