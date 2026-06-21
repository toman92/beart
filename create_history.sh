#!/bin/bash
set -e

PROJECT="BRT"

echo "Creating Labels..."
beart label create --project "$PROJECT" --name "docs" --color "#aaaaaa" || true
beart label create --project "$PROJECT" --name "core" --color "#ff0000" || true
beart label create --project "$PROJECT" --name "ipc" --color "#ff8800" || true
beart label create --project "$PROJECT" --name "cli" --color "#00ff00" || true
beart label create --project "$PROJECT" --name "daemon" --color "#0000ff" || true
beart label create --project "$PROJECT" --name "mcp" --color "#aa00ff" || true
beart label create --project "$PROJECT" --name "tui" --color "#ff00ff" || true
beart label create --project "$PROJECT" --name "ci" --color "#00ffff" || true
beart label create --project "$PROJECT" --name "ops" --color "#aaaa00" || true
beart label create --project "$PROJECT" --name "bug" --color "#ff0000" || true

echo "Creating Iterations..."
# Capture iteration IDs
ITER_P0=$(beart --json iteration create --project "$PROJECT" --name "Phase 0: Skeleton & Design" --start 2026-06-01 --end 2026-06-05 | grep -oP '"id":\s*"\K[^"]+')
ITER_W1=$(beart --json iteration create --project "$PROJECT" --name "Wave 1: Core & IPC" --start 2026-06-06 --end 2026-06-10 | grep -oP '"id":\s*"\K[^"]+')
ITER_W2=$(beart --json iteration create --project "$PROJECT" --name "Wave 2: Frontends" --start 2026-06-11 --end 2026-06-15 | grep -oP '"id":\s*"\K[^"]+')
ITER_W3=$(beart --json iteration create --project "$PROJECT" --name "Wave 3: CI, Testing & Polish" --start 2026-06-16 --end 2026-06-20 | grep -oP '"id":\s*"\K[^"]+')
ITER_W4=$(beart --json iteration create --project "$PROJECT" --name "Wave 4: Post-Launch Support" --start 2026-06-21 --end 2026-06-25 | grep -oP '"id":\s*"\K[^"]+')

# We need the label IDs to attach them.
# For simplicity, we can fetch them but wait, the beart CLI issue create doesn't seem to take labels directly in standard arguments easily if we don't know the format. Let's check `beart issue create --help`.
