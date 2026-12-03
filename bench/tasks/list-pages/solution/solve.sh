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
        return {"orders": [dict(order) for order in self.orders.values()]}' '        validate.fields(body, (), ("limit", "cursor"))
        orders = [dict(order) for order in self.orders.values()]
        if "cursor" in body:
            ids = [order["order_id"] for order in orders]
            orders = orders[ids.index(self._order(body["cursor"])["order_id"]) + 1:]
        if "limit" not in body:
            return {"orders": orders}
        limit = body["limit"]
        if not isinstance(limit, int) or limit < 1:
            raise invalid("limit must be a positive integer")
        page = orders[:limit]
        return {"orders": page, "next_cursor": page[-1]["order_id"] if len(orders) > limit else None}'

cd "$REPO_SDK"
edit shopclient/client.py '    def quote(self' '    def list_page(self, limit, cursor=None):
        body = {"limit": limit} if cursor is None else {"limit": limit, "cursor": cursor}
        page = self._call("orders.list", **body)
        return page["orders"], page["next_cursor"]

    def quote(self'

cd "$REPO_DOCS"
edit reference.md '## quote(' '## list_page(limit, cursor=None)

Returns `(orders, next_cursor)`.

## quote('
edit changelog.md '## Unreleased
' '## Unreleased

- [sdk] New list_page method.
'

commit "$REPO_API" "page through orders"
commit "$REPO_SDK" "add list_page"
commit "$REPO_DOCS" "document paging"
