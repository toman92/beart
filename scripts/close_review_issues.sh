#!/usr/bin/env bash
# Close review issues and record the seamless upgrade work.
# Usage: ./scripts/close_review_issues.sh
set -euo pipefail

if ! beart doctor >/dev/null 2>&1; then
    echo "beart doctor failed — start the daemon first:" >&2
    echo "  ./deploy/upgrade.sh --restart-mcp" >&2
    exit 1
fi

KEY=$(beart --json issue create --project BRT \
    --title "Ops: seamless upgrade via unlink-and-replace (no Text file busy)" \
    --description "Production-grade install/upgrade: beart upgrade, deploy/upgrade.sh, install_binary unlink-and-replace. Commit 46ff3d2." \
    --priority medium \
    | python3 -c "import json,sys; print(json.load(sys.stdin)['issue_key'])")

beart issue state "$KEY" done
echo "Created and closed $KEY"

beart --json issue list --state review --limit 200 | python3 -c "
import json,sys,subprocess
data=json.load(sys.stdin)
for item in data.get('items',[]):
    key=item['issue_key']
    subprocess.run(['beart','issue','state',key,'done'], check=True)
    print(f'Closed {key}')
"

echo "Done."
