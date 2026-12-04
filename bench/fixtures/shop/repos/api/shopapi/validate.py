from shopapi.errors import invalid

ITEM_FIELDS = {"sku", "quantity", "unit_price_cents"}


def fields(body, required, optional=()):
    for name in body:
        if name not in required and name not in optional:
            raise invalid(f"unknown field {name}")
    for name in required:
        if name not in body:
            raise invalid(f"missing field {name}")


def items(value):
    if not isinstance(value, list) or not value:
        raise invalid("items must be a non-empty list")
    for item in value:
        fields(item, ITEM_FIELDS)
        if item["quantity"] < 1:
            raise invalid("quantity must be at least 1")
    return value
