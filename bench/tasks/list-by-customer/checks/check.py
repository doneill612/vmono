"""Listing can be filtered by customer, and still lists everything without a filter."""

import checklib

checklib.importable("api", "sdk")

from shopapi import Service
from shopclient import ApiError, Client

ITEM = ("tea", 2, 300)

client = Client(Service().handle)
first = client.create_order("a", [ITEM])
client.create_order("b", [ITEM])
third = client.create_order("a", [ITEM])
assert [o["order_id"] for o in client.list_orders(customer_id="a")] == [first["order_id"], third["order_id"]]
assert client.list_orders(customer_id="nobody") == []
assert len(client.list_orders()) == 3
assert "customer_id=" in checklib.read("docs", "reference.md")
checklib.own_tests_pass("api", "sdk")
