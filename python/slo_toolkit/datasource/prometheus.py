from __future__ import annotations

from datetime import datetime

import requests


class PrometheusClient:
    def __init__(self, base_url: str, timeout: int = 30) -> None:
        self._base = base_url.rstrip("/")
        self._timeout = timeout
        self._session = requests.Session()

    def query_instant(self, query: str) -> float:
        resp = self._session.get(
            f"{self._base}/api/v1/query",
            params={"query": query},
            timeout=self._timeout,
        )
        resp.raise_for_status()
        data = resp.json()
        if data["status"] != "success":
            raise RuntimeError(f"Prometheus error: {data.get('error')}")
        result = data["data"]["result"]
        if not result:
            raise ValueError(f"Empty result for query: {query}")
        return float(result[0]["value"][1])

    def query_range(self, query: str, start: datetime, end: datetime) -> float:
        duration_hours = (end - start).total_seconds() / 3600
        if duration_hours >= 24 and duration_hours % 24 == 0:
            window = f"{int(duration_hours // 24)}d"
        else:
            window = f"{int(duration_hours)}h"

        wrapped = f"sum(increase(({query})[{window}:]))"
        return self.query_instant(wrapped)
