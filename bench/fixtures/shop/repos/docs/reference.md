# Client reference

A line is a `(sku, quantity, unit_price_cents)` tuple.

## create_order(customer_id, lines)

Creates an open order and returns it.

## get_order(order_id)

Returns one order.

## list_orders()

Returns every order, oldest first.

## quote(lines, discount_percent=0)

Returns what the lines would cost.
