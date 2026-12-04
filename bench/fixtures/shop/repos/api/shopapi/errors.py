class RequestError(Exception):
    """A request the service refuses, with the status and code it answers."""

    def __init__(self, status, code, message):
        super().__init__(message)
        self.status = status
        self.code = code
        self.message = message


def invalid(message):
    return RequestError(400, "validation_error", message)


def not_found(message):
    return RequestError(404, "not_found", message)
