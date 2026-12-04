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

cd "$REPO_SDK"
edit shopclient/client.py 'class ApiError(Exception):' 'import warnings


class ApiError(Exception):'
edit shopclient/client.py '    def get_order(self, order_id):
        return self._call("orders.get", order_id=order_id)' '    def fetch_order(self, order_id):
        return self._call("orders.get", order_id=order_id)

    def get_order(self, order_id):
        warnings.warn("get_order is now fetch_order", DeprecationWarning, stacklevel=2)
        return self.fetch_order(order_id)'

cd "$REPO_DOCS"
edit reference.md '## get_order(order_id)

Returns one order.' '## fetch_order(order_id)

Returns one order. `get_order` is deprecated.'
edit changelog.md '## Unreleased
' '## Unreleased

- [sdk] get_order is renamed to fetch_order.
'

commit "$REPO_SDK" "rename get_order to fetch_order"
commit "$REPO_DOCS" "document fetch_order"
