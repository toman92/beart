---
trigger: always_on
---

# Beart core reliability — CRITICAL stop protocol

CRITICAL stop-work protocol when Beart CLI, daemon, or MCP fails

**CLI, daemon, and MCP must be 100% reliable.** Features and improvements do not matter until the core architecture is robust. This rule overrides all other work in this repo.

## When to STOP instantly (no exceptions)

Stop **all** feature work, reviews, and commits the moment any of these occur:

- Beart MCP returns **Not connected**, **Connection closed**, or repeated tool failures
- `beart` CLI errors that are not user input mistakes
- Daemon unavailable, socket errors, audit/tamper failures during normal ops
- Any bug in **CLI**, **beartd**, **beart-mcp**, **core**, or **ipc**

**Do not** continue verifying in-review tickets. **Do not** use CLI as a silent workaround without filing a critical issue.

## Required agent actions

1. **Stop** current task immediately (stash WIP if needed: `git stash push -m "blocked: <reason>"`).
2. **Create a CRITICAL Beart issue** (priority `urgent`, title prefix `CRITICAL:`) with exact error text, operation attempted, log snippets, and whether CLI still works.
3. **Move blocked issues back to `backlog`** and note the blocker.
4. **Refocus 100%** on the critical issue until fixed, tested, user-verified, committed, and closed.
5. **Resume** previous work only after the critical issue is `done` and MCP/CLI verified in the same session.

## Priority order (always)

1. **Core reliability** — CLI, daemon, MCP, ipc, core
2. Everything else — TUI, features, docs (only when core is solid)

See `docs/mcp.md` § Connection resilience. When Beart fails **outside** this repo, agents file a CRITICAL BRT issue only (see `~/.cursor/rules/beart-critical-reliability.mdc`).
