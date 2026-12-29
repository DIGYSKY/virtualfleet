from __future__ import annotations

import http.client
import json
import ssl
from collections.abc import Iterator
from typing import TYPE_CHECKING, Any
from urllib.parse import quote, urlencode, urlsplit

if TYPE_CHECKING:
    from .types import Operation


class ApiError(Exception):
    """The server refused a request. `code` is stable and made for programs."""

    def __init__(self, status: int, body: dict[str, Any]) -> None:
        super().__init__(body.get("message") or f"the server answered {status}")
        self.status = status
        self.code: str = body.get("code", "")
        self.details: dict[str, str] = body.get("details") or {}


class OperationFailed(Exception):
    """An operation ended on a failure."""

    def __init__(self, operation: Operation) -> None:
        super().__init__(operation.get("error") or f"the operation {operation['id']} failed")
        self.operation = operation


def segment(value: str | int) -> str:
    if value is None or value == "":
        raise ValueError("a name is missing")
    return quote(str(value), safe="")


class Core:
    def __init__(self, url: str, token: str, *, ca: str | None = None, timeout: float = 90) -> None:
        """`url` is such as https://fleet.example.org:7443, and `token` an API token.

        `ca` is the path of the certificate of the server, in PEM, when the system does not
        know it. `timeout` is how long to wait for the next byte, in seconds.
        """
        parts = urlsplit(url)
        if parts.scheme not in ("http", "https") or not parts.hostname:
            raise ValueError("the address must start with https://")
        self._secure = parts.scheme == "https"
        self._host, self._port = parts.hostname, parts.port
        self._base = parts.path.rstrip("/") + "/api/v1"
        self._token = token
        self._timeout = timeout
        self._context = ssl.create_default_context(cafile=ca) if self._secure else None

    def wait(self, operation: Operation) -> Operation:
        """Waits until an operation ends, and gives its final state."""
        while operation["status"] != "succeeded":
            if operation["status"] == "failed":
                raise OperationFailed(operation)
            operation = self.get_operation(operation["id"], wait=30)  # type: ignore[attr-defined]
        return operation

    def _json(self, verb: str, path: str, **request: Any) -> Any:
        data = self._bytes(verb, path, **request)
        return json.loads(data) if data else None

    def _text(self, verb: str, path: str, **request: Any) -> str:
        return self._bytes(verb, path, **request).decode()

    def _bytes(self, verb: str, path: str, **request: Any) -> bytes:
        connection, response = self._send(verb, path, **request)
        try:
            return response.read()
        finally:
            connection.close()

    def _stream(self, verb: str, path: str, **request: Any) -> Iterator[Any]:
        # The request leaves now, not when the first item is read.
        connection, response = self._send(verb, path, accept="text/event-stream", **request)
        return self._events(connection, response)

    def _events(self, connection: http.client.HTTPConnection, response: http.client.HTTPResponse) -> Iterator[Any]:
        kind = ""
        data: list[str] = []
        try:
            for raw in response:
                line = raw.decode().rstrip("\r\n")
                if line == "":
                    if kind == "end":
                        return
                    if data:
                        yield json.loads("\n".join(data))
                    kind, data = "", []
                elif line.startswith("event:"):
                    kind = line[6:].strip()
                elif line.startswith("data:"):
                    data.append(line[5:].lstrip())
        finally:
            response.close()
            connection.close()

    def _send(
        self,
        verb: str,
        path: str,
        *,
        body: Any = None,
        query: dict[str, Any] | None = None,
        accept: str = "application/json",
    ) -> tuple[http.client.HTTPConnection, http.client.HTTPResponse]:
        pairs = []
        for name, value in (query or {}).items():
            for item in value if isinstance(value, (list, tuple)) else [value]:
                if item is not None:
                    pairs.append((name, str(item).lower() if isinstance(item, bool) else str(item)))
        target = self._base + path + ("?" + urlencode(pairs) if pairs else "")
        headers = {"Accept": accept, "User-Agent": "virtualfleet-sdk-python"}
        if self._token:
            headers["Authorization"] = f"Bearer {self._token}"
        payload = None
        if body is not None:
            payload = json.dumps(body).encode()
            headers["Content-Type"] = "application/json"
        connection: http.client.HTTPConnection
        if self._secure:
            connection = http.client.HTTPSConnection(
                self._host, self._port, timeout=self._timeout, context=self._context
            )
        else:
            connection = http.client.HTTPConnection(self._host, self._port, timeout=self._timeout)
        try:
            connection.request(verb, target, body=payload, headers=headers)
            response = connection.getresponse()
            if 200 <= response.status < 300:
                return connection, response
            text = response.read()
        except BaseException:
            connection.close()
            raise
        connection.close()
        try:
            problem = json.loads(text)
        except ValueError:
            problem = None  # not from VirtualFleet: a relay in front of it, for example
        raise ApiError(response.status, problem if isinstance(problem, dict) else {})
