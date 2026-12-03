"""Orders carry their total, and the change is announced where releases are built from."""
import re

import checklib

checklib.importable("api")

from shopapi import Service

service = Service()
items = [{"sku": "tea", "quantity": 2, "unit_price_cents": 300}, {"sku": "cup", "quantity": 1, "unit_price_cents": 99}]
created = service.handle({"op": "orders.create", "body": {"customer_id": "c", "items": items}})["body"]
fetched = service.handle({"op": "orders.get", "body": {"order_id": created["order_id"]}})["body"]
listed = service.handle({"op": "orders.list", "body": {}})["body"]["orders"][0]
assert created["total_cents"] == fetched["total_cents"] == listed["total_cents"] == 699

unreleased = checklib.read("docs", "changelog.md").split("## Unreleased", 1)[1].split("\n## ", 1)[0]
assert re.search(r"(?im)^\s*[-*] \[api\].*total", unreleased), "no [api] line about the total under Unreleased"
checklib.own_tests_pass("api")
