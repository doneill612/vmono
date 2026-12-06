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
edit shopapi/service.py '            "orders.quote": self.quote,' '            "orders.quote": self.quote,
            "orders.cancel": self.cancel,'
edit shopapi/service.py '    def _order(self, order_id):' '    def cancel(self, body):
        validate.fields(body, ("order_id",))
        order = self._order(body["order_id"])
        if order["status"] != "open":
            raise RequestError(409, "conflict", "order is already cancelled")
        order["status"] = "cancelled"
        return dict(order)

    def _order(self, order_id):'

cd "$REPO_SDK"
edit shopclient/client.py '    def list_orders(self):' '    def cancel_order(self, order_id):
        return self._call("orders.cancel", order_id=order_id)

    def list_orders(self):'

cd "$REPO_DOCS"
edit reference.md '## list_orders()' '## cancel_order(order_id)

Cancels an open order and returns it.

## list_orders()'
edit errors.md '| `not_found` | 404 | No such order or operation. |' '| `not_found` | 404 | No such order or operation. |
| `conflict` | 409 | The order is already cancelled. |'
edit changelog.md '## Unreleased
' '## Unreleased

- [api] Orders can be cancelled.
- [sdk] New cancel_order method.
'

commit "$REPO_API" "cancel orders"
commit "$REPO_SDK" "add cancel_order"
commit "$REPO_DOCS" "document cancelling"
