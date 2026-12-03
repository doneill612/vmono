#!/bin/bash
# Reference solution, replayed by Harbor's oracle agent.
set -euo pipefail

# Replace text that must occur exactly once in a file.
edit() {
    python3 - "$1" "$2" "$3" <<'PY'
import sys
path, old, new = sys.argv[1:]
text = open(path).read()
assert text.count(old) == 1, f"{path}: {old!r}"
open(path, "w").write(text.replace(old, new))
PY
}

commit() {
    git -C "$1" checkout -q -B "$BENCH_BRANCH"
    git -C "$1" add -A
    git -C "$1" commit -q -m "$2"
}

cd "$REPO_API"
edit shopapi/config.py '"""Settings of the service and their defaults."""
' '"""Settings of the service and their defaults."""

import os
'
edit shopapi/config.py '    "currency": "EUR",' '    "currency": "EUR",
    "max_items": 50,'
edit shopapi/config.py '    return {**DEFAULTS, **(overrides or {})}' '    environment = {}
    for name, default in DEFAULTS.items():
        value = os.environ.get("SHOP_" + name.upper())
        if value is not None:
            environment[name] = type(default)(value)
    return {**DEFAULTS, **environment, **(overrides or {})}'
edit shopapi/service.py '        order = {' '        if len(validate.items(body["items"])) > self.settings["max_items"]:
            raise invalid("too many items")
        order = {'

cd "$REPO_DOCS"
edit configuration.md '| `currency` | `EUR` | The currency of every price. |' '| `currency` (`SHOP_CURRENCY`) | `EUR` | The currency of every price. |
| `max_items` (`SHOP_MAX_ITEMS`) | `50` | The most items an order may have. |'
edit changelog.md '## Unreleased
' '## Unreleased

- [api] Orders are limited to max_items items.
'

commit "$REPO_API" "limit the items of an order"
commit "$REPO_DOCS" "document max_items"
