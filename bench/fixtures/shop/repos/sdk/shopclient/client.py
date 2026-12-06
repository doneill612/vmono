class ApiError(Exception):
    def __init__(self, status, code, message):
        super().__init__(f"{code}: {message}")
        self.status = status
        self.code = code


class Client:
    """Calls the order service. A line is a `(sku, quantity, unit_price_cents)` tuple."""

    def __init__(self, send):
        self._send = send

    def create_order(self, customer_id, lines):
        return self._call("orders.create", customer_id=customer_id, items=_items(lines))

    def get_order(self, order_id):
        return self._call("orders.get", order_id=order_id)

    def list_orders(self):
        return self._call("orders.list")["orders"]

    def quote(self, lines, discount_percent=0):
        return self._call("orders.quote", items=_items(lines), discount=discount_percent)

    def _call(self, op, **body):
        response = self._send({"op": op, "body": body})
        if response["status"] >= 400:
            error = response["body"]
            raise ApiError(response["status"], error["code"], error["message"])
        return response["body"]


def _items(lines):
    return [{"sku": sku, "quantity": quantity, "unit_price_cents": price} for sku, quantity, price in lines]
