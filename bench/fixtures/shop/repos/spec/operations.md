# Operations

A request is `{"op": ..., "body": {...}}`. A response is `{"status": ..., "body": {...}}`.

| Operation | Body | Answers |
| --- | --- | --- |
| `orders.create` | `customer_id`, `items` | the order |
| `orders.get` | `order_id` | the order |
| `orders.list` | optional `customer_id`, `limit`, `cursor` | `orders`, and `next_cursor` when `limit` is given |
| `orders.quote` | `items`, optional `discount_percent` | `amount_due_cents`, `currency` |
| `orders.cancel` | `order_id` | the order, with status `cancelled` |

## Listing

Orders are listed oldest first. `customer_id` keeps only that customer's orders.
`limit` is a positive integer: at most that many orders are answered, and
`next_cursor` is the `order_id` of the last one if more follow, otherwise null.
`cursor` is a previous `next_cursor`: listing starts after that order.

## Cancelling

Only an open order can be cancelled. Cancelling a cancelled order answers
status 409 with code `conflict`. An unknown order answers `not_found`.
