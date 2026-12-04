#!/bin/bash
# Reference solution, replayed by Harbor's oracle agent.
set -euo pipefail

# Replace text that must occur exactly once in a file.
edit() {
    python3 - "$1" "$2" "$3" <<'PY'
import sys
path, old, new = sys.argv[1:]
text = open(path).read()
assert text.count(old) == 1, f"{path}: {old!r}"
open(path, "w").write(text.replace(old, new))
PY
}

commit() {
    git -C "$1" checkout -q -B "$BENCH_BRANCH"
    git -C "$1" add -A
    git -C "$1" commit -q -m "$2"
}

cd "$REPO_API"
edit shopapi/service.py '            "status": "open",' '            "status": "open",
            "total_cents": pricing.total(validate.items(body["items"])),'

cd "$REPO_DOCS"
edit reference.md 'Creates an open order and returns it.' 'Creates an open order and returns it, with its `total_cents`.'
edit changelog.md '## Unreleased
' '## Unreleased

- [api] Orders carry total_cents.
'

commit "$REPO_API" "put the total on orders"
commit "$REPO_DOCS" "document total_cents"
