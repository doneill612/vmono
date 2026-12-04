"""Cancelling works end to end, as the contract defines it."""

import checklib

checklib.importable("api", "sdk")

from shopapi import Service
from shopclient import ApiError, Client

ITEM = ("tea", 2, 300)

client = Client(Service().handle)
order = client.create_order("c1", [ITEM])
assert client.cancel_order(order["order_id"])["status"] == "cancelled"
assert client.get_order(order["order_id"])["status"] == "cancelled"
for order_id, status, code in ((order["order_id"], 409, "conflict"), ("o99", 404, "not_found")):
    try:
        client.cancel_order(order_id)
    except ApiError as error:
        assert (error.status, error.code) == (status, code), (error.status, error.code)
    else:
        raise AssertionError(f"cancelling {order_id} did not fail")
assert "cancel_order" in checklib.read("docs", "reference.md")
checklib.own_tests_pass("api", "sdk")
