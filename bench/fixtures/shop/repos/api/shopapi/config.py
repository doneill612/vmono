"""Settings of the service and their defaults."""

DEFAULTS = {
    "currency": "EUR",
}


def load(overrides=None):
    return {**DEFAULTS, **(overrides or {})}
