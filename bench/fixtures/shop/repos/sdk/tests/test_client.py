import unittest

from shopclient import ApiError, Client


class ClientTest(unittest.TestCase):
    def test_sends_lines_as_items(self):
        sent = []
        client = Client(lambda request: sent.append(request) or {"status": 200, "body": {}})
        client.create_order("c1", [("tea", 2, 300)])
        self.assertEqual(sent[0]["body"]["items"], [{"sku": "tea", "quantity": 2, "unit_price_cents": 300}])

    def test_raises_on_refusal(self):
        refusal = {"status": 404, "body": {"code": "not_found", "message": "no order o9"}}
        with self.assertRaises(ApiError) as caught:
            Client(lambda request: refusal).get_order("o9")
        self.assertEqual(caught.exception.code, "not_found")
