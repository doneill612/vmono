"""Money is integer cents throughout."""


def total(items):
    return sum(item["quantity"] * item["unit_price_cents"] for item in items)


def discounted(total_cents, percent):
    return round(total_cents * (100 - percent) / 100)
