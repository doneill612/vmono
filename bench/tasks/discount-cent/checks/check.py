"""Discounts round the way the contract says."""
import checklib

checklib.importable("api")

from shopapi import Service


def due(price, percent):
    item = {"sku": "tea", "quantity": 1, "unit_price_cents": price}
    return Service().handle({"op": "orders.quote", "body": {"items": [item], "discount_percent": percent}})["body"]["amount_due_cents"]


# The discount amount is rounded down, so what is due is rounded up.
for price, percent, expected in ((25, 10, 23), (35, 10, 32), (99, 50, 50), (1, 99, 1), (200, 25, 150), (100, 100, 0)):
    assert due(price, percent) == expected, (price, percent, due(price, percent))
checklib.own_tests_pass("api")
