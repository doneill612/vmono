import unittest

from shopapi import Service

ITEM = {"sku": "tea", "quantity": 2, "unit_price_cents": 300}


class ServiceTest(unittest.TestCase):
    def call(self, service, op, **body):
        return service.handle({"op": op, "body": body})

    def test_create_and_get(self):
        service = Service()
        created = self.call(service, "orders.create", customer_id="c1", items=[ITEM])["body"]
        self.assertEqual(self.call(service, "orders.get", order_id=created["order_id"])["body"], created)

    def test_unknown_field(self):
        response = self.call(Service(), "orders.create", customer_id="c1", items=[ITEM], colour="red")
        self.assertEqual(response["body"]["code"], "validation_error")

    def test_quote(self):
        response = self.call(Service(), "orders.quote", items=[ITEM], discount_percent=50)
        self.assertEqual(response["body"]["amount_due_cents"], 300)
