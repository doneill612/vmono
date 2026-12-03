"""Quotes work through the client, and the service still takes the contract's field."""

import checklib

checklib.importable("api", "sdk")

from shopapi import Service
from shopclient import ApiError, Client

ITEM = ("tea", 2, 300)

service = Service()
client = Client(service.handle)
assert client.quote([ITEM])["amount_due_cents"] == 600
assert client.quote([ITEM], discount_percent=50)["amount_due_cents"] == 300
items = [{"sku": "tea", "quantity": 2, "unit_price_cents": 300}]
direct = service.handle({"op": "orders.quote", "body": {"items": items, "discount_percent": 50}})
assert direct["status"] == 200, direct
checklib.own_tests_pass("api", "sdk")
