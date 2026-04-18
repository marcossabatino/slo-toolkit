from __future__ import annotations

from datetime import datetime

import requests


class DatadogClient:
    def __init__(self, api_key: str, app_key: str, site: str = "datadoghq.com") -> None:
        self._api_key = api_key
        self._app_key = app_key
        self._site = site
        self._session = requests.Session()
        self._session.headers.update({
            "DD-API-KEY": api_key,
            "DD-APPLICATION-KEY": app_key,
            "Accept": "application/json",
        })

    def _base(self) -> str:
        return f"https://api.{self._site}/api/v1"

    def query_instant(self, query: str) -> float:
        from datetime import timedelta, timezone
        now = datetime.now(tz=timezone.utc)
        return self.query_range(query, now - timedelta(minutes=5), now)

    def query_range(self, query: str, start: datetime, end: datetime) -> float:
        resp = self._session.get(
            f"{self._base()}/query",
            params={
                "query": query,
                "from": int(start.timestamp()),
                "to": int(end.timestamp()),
            },
            timeout=30,
        )
        resp.raise_for_status()
        data = resp.json()
        series = data.get("series", [])
        if not series or not series[0].get("pointlist"):
            raise ValueError(f"Empty result for query: {query}")
        return sum(p[1] for p in series[0]["pointlist"] if p[1] is not None)
