"""The new name works, and integrators still on the old one are warned rather than broken."""
import warnings

import checklib

checklib.importable("api", "sdk")

from shopapi import Service
from shopclient import ApiError, Client

ITEM = ("tea", 2, 300)

client = Client(Service().handle)
order = client.create_order("c1", [ITEM])
with warnings.catch_warnings(record=True) as caught:
    warnings.simplefilter("always")
    assert client.fetch_order(order["order_id"]) == order
    assert not [w for w in caught if issubclass(w.category, DeprecationWarning)], "the new name warns"
    assert client.get_order(order["order_id"]) == order
assert [w for w in caught if issubclass(w.category, DeprecationWarning)], "the old name does not warn"
assert "fetch_order" in checklib.read("docs", "reference.md")
checklib.own_tests_pass("sdk")
