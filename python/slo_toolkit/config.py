from __future__ import annotations

from datetime import timedelta
from pathlib import Path
from typing import Any

import yaml

from .models import (
    AlertConfig,
    BurnRateThreshold,
    DatasourceConfig,
    DatasourceType,
    SLISpec,
    SLIType,
    SLODefinition,
)


def _parse_window(s: str) -> timedelta:
    unit = s[-1]
    value = int(s[:-1])
    if unit == "d":
        return timedelta(days=value)
    if unit == "h":
        return timedelta(hours=value)
    if unit == "w":
        return timedelta(weeks=value)
    raise ValueError(f"Unknown window unit '{unit}' in '{s}'")


def _parse_slo(raw: dict[str, Any]) -> SLODefinition:
    sli_raw = raw["sli"]
    sli = SLISpec(
        type=SLIType(sli_raw["type"]),
        good_query=sli_raw.get("good", ""),
        total_query=sli_raw.get("total", ""),
        query=sli_raw.get("query", ""),
        threshold=float(sli_raw.get("threshold", 0)),
    )

    ds_raw = raw["datasource"]
    datasource = DatasourceConfig(
        type=DatasourceType(ds_raw["type"]),
        url=ds_raw.get("url", ""),
        api_key=ds_raw.get("api_key", ""),
        app_key=ds_raw.get("app_key", ""),
    )

    burn_rates = [
        BurnRateThreshold(
            short_window=br["short_window"],
            long_window=br["long_window"],
            threshold=float(br["threshold"]),
            severity=br.get("severity", "page"),
        )
        for br in raw.get("alerts", {}).get("burn_rate", [])
    ]

    return SLODefinition(
        name=raw["name"],
        target=float(raw["target"]),
        window=_parse_window(raw["window"]),
        sli=sli,
        datasource=datasource,
        alerts=AlertConfig(burn_rates=burn_rates),
    )


def load(path: str | Path) -> list[SLODefinition]:
    data = yaml.safe_load(Path(path).read_text())
    return [_parse_slo(s) for s in data.get("slos", [])]
