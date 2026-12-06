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
edit shopapi/service.py '        validate.fields(body, ())
        return {"orders": [dict(order) for order in self.orders.values()]}' '        validate.fields(body, (), ("customer_id",))
        wanted = body.get("customer_id")
        return {"orders": [dict(o) for o in self.orders.values() if wanted in (None, o["customer_id"])]}'

cd "$REPO_SDK"
edit shopclient/client.py '    def list_orders(self):
        return self._call("orders.list")["orders"]' '    def list_orders(self, customer_id=None):
        body = {} if customer_id is None else {"customer_id": customer_id}
        return self._call("orders.list", **body)["orders"]'

cd "$REPO_DOCS"
edit reference.md '## list_orders()

Returns every order, oldest first.' '## list_orders(customer_id=None)

Returns every order, oldest first. With `customer_id=...`, only theirs.'
edit changelog.md '## Unreleased
' '## Unreleased

- [sdk] list_orders can filter by customer.
'

commit "$REPO_API" "filter orders by customer"
commit "$REPO_SDK" "filter list_orders by customer"
commit "$REPO_DOCS" "document the customer filter"
