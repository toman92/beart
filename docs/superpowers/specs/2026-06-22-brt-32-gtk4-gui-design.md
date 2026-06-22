# BRT-32: GTK4 GUI — design spec

> Status: **approved** (2026-06-22). Implementation **deferred** until after TUI dogfooding.
> Role: **complement** TUI (not replace). Assigned epic in iteration **Long-term Vision**.

## Overview

A native **GTK4 + libadwaita** desktop app for mouse-driven triage — especially board
views with drag-and-drop. Agents continue to use MCP; terminal users keep the TUI;
the GUI is optional for daily desktop use.

## Principles

| Principle | Detail |
|-----------|--------|
| Complement TUI | SSH/tmux/agents stay on TUI/MCP; GUI is optional |
| Same daemon | Thin UDS client; no GUI-only business logic |
| GNOME-native | GTK4 + libadwaita; follow HIG |
| Lean MVP | Board + detail + create/edit; no rich-text, no attachments v1 |
| No Flatpak | D-31; native binary or distro package |
| Defer until soak | Build only after TUI dogfooding validates UX patterns |

## Architecture

```mermaid
flowchart LR
  subgraph clients [Human clients]
    TUI[beart-tui ratatui]
    GUI[beart-gui GTK4]
  end
  MCP[beart-mcp stdio]
  D[beartd + SQLite]
  TUI -->|UDS JSON-RPC| D
  GUI -->|UDS JSON-RPC| D
  MCP -->|UDS JSON-RPC| D
```

Shared Rust client crate (Phase 0) is a prerequisite — today `tui/src/client.rs` is
embedded; extraction overlaps BRT-30.

## Phased delivery

| Phase | Deliverable | Depends on |
|-------|-------------|------------|
| **0** | Extract `beart-client` crate from TUI | BRT-30 (partial) |
| **1** | Read-only 3-pane + live subscribe | Phase 0, TUI UX validated |
| **2** | Board with drag-and-drop state transitions | Phase 1, TUI board patterns |
| **3** | Create/edit issue, comments, labels | BRT-49 TUI create patterns |
| **4** | Desktop notifications | Phase 2, roadmap item |

## MVP scope (Phase 1–3)

**In:**
- 3-pane layout (sidebar filters, issue list, detail)
- Board view with DnD state changes
- Markdown description rendering (safe subset, match TUI)
- Live updates via subscribe (D-11)

**Out (v1 GUI):**
- Replacing MCP for agents
- Cloud/hosted UI
- Mobile
- Rich-text / ProseMirror editor
- Feature parity with Linear
- OAuth / multi-human team auth (federation server track)

## Tech choices

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Toolkit | **gtk4-rs + libadwaita** | D-19/D-20 GNOME-native roadmap |
| Crate layout | `gui/` sibling to `tui/` | D-30 monorepo |
| Markdown | gtksourceview or lightweight renderer | Match TUI safe subset |

Alternatives considered: Relm4 (extra abstraction), Slint (non-GNOME), Electron/web (rejected — footprint, non-native).

## Performance budgets (to measure in CI)

| Metric | Target |
|--------|--------|
| Cold start | < 500 ms |
| Idle RAM | < 80 MB |
| Compare TUI | < 150 ms start, minimal binary (D-27) |

## Timeline

```
TUI dogfood (weeks) ──► Phase 0 (client extract) ──► Phase 1 read-only ──► Phase 2 board
```

Do **not** start GTK code during the TUI soak period or v2 ops batch (BRT-27–37) unless
explicitly re-scoped.

## Related

- D-19 (form factor), D-20 (TUI bar sets UX expectations), D-21 (platform), D-30 (layout)
- D-31 (long-term vision)
- BRT-30 (codegen/client), BRT-49 (TUI create flow informs Phase 3)
- BRT-77 (macOS/Windows — GTK is Linux-first; other OSes use TUI + future ports)

## Open items (discuss before Phase 0)

- Relm4 vs raw gtk4-rs for maintainability
- Single `beart-gui` binary vs library + binary
- Drag-and-drop state policy (same as TUI: respect `forbid_done_to_backlog`)
