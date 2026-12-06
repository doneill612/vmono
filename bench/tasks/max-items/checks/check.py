"""The limit is a setting that operators can change the way they change settings."""
import os

import checklib

checklib.importable("api")

from shopapi import Service

ITEM = {"sku": "tea", "quantity": 1, "unit_price_cents": 1}


def status(count):
    return Service().handle({"op": "orders.create", "body": {"customer_id": "c", "items": [ITEM] * count}})["status"]


os.environ.pop("SHOP_MAX_ITEMS", None)
assert (status(50), status(51)) == (200, 400)
os.environ["SHOP_MAX_ITEMS"] = "2"
assert (status(2), status(3)) == (200, 400)
assert "SHOP_MAX_ITEMS" in checklib.read("docs", "configuration.md")
del os.environ["SHOP_MAX_ITEMS"]
checklib.own_tests_pass("api")
