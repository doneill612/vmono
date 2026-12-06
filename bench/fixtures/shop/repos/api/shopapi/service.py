from shopapi import config, pricing, validate
from shopapi.errors import RequestError, invalid, not_found


class Service:
    """Orders held in memory."""

    def __init__(self, settings=None):
        self.settings = config.load(settings)
        self.orders = {}

    def handle(self, request):
        operations = {
            "orders.create": self.create,
            "orders.get": self.get,
            "orders.list": self.list,
            "orders.quote": self.quote,
        }
        try:
            operation = operations.get(request.get("op"))
            if operation is None:
                raise not_found(f"no operation {request.get('op')}")
            return {"status": 200, "body": operation(request.get("body", {}))}
        except RequestError as error:
            return {"status": error.status, "body": {"code": error.code, "message": error.message}}

    def create(self, body):
        validate.fields(body, ("customer_id", "items"))
        order = {
            "order_id": f"o{len(self.orders) + 1}",
            "customer_id": body["customer_id"],
            "items": validate.items(body["items"]),
            "status": "open",
        }
        self.orders[order["order_id"]] = order
        return dict(order)

    def get(self, body):
        validate.fields(body, ("order_id",))
        return dict(self._order(body["order_id"]))

    def list(self, body):
        validate.fields(body, ())
        return {"orders": [dict(order) for order in self.orders.values()]}

    def quote(self, body):
        validate.fields(body, ("items",), ("discount_percent",))
        percent = body.get("discount_percent", 0)
        if not 0 <= percent <= 100:
            raise invalid("discount_percent must be between 0 and 100")
        due = pricing.discounted(pricing.total(validate.items(body["items"])), percent)
        return {"amount_due_cents": due, "currency": self.settings["currency"]}

    def _order(self, order_id):
        if order_id not in self.orders:
            raise not_found(f"no order {order_id}")
        return self.orders[order_id]
