# Fields

An item has `sku` (string), `quantity` (integer, at least 1) and
`unit_price_cents` (integer).

`discount_percent` is an integer from 0 to 100.

An order has `order_id`, `customer_id`, `items` and `status` (`open` or
`cancelled`).
