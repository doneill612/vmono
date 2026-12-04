"""Paging follows the contract, through the client."""

import checklib

checklib.importable("api", "sdk")

from shopapi import Service
from shopclient import ApiError, Client

ITEM = ("tea", 2, 300)

service = Service()
client = Client(service.handle)
ids = [client.create_order("c1", [ITEM])["order_id"] for _ in range(5)]
seen, cursor = [], None
for expected in (2, 2, 1):
    orders, cursor = client.list_page(2, cursor) if cursor else client.list_page(2)
    assert len(orders) == expected
    seen += [o["order_id"] for o in orders]
assert seen == ids and cursor is None
orders, cursor = client.list_page(5)
assert len(orders) == 5 and cursor is None
assert service.handle({"op": "orders.list", "body": {"limit": 0}})["status"] == 400
assert len(client.list_orders()) == 5
assert "list_page" in checklib.read("docs", "reference.md")
checklib.own_tests_pass("api", "sdk")
