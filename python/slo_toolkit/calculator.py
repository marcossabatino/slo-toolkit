from __future__ import annotations

from datetime import datetime, timedelta, timezone
from typing import Optional

from .models import (
    ComplianceResult,
    ErrorBudget,
    SLIResult,
    SLIType,
    SLODefinition,
)


def _calculate_budget(
    name: str,
    target: float,
    window: timedelta,
    current_sli: float,
) -> ErrorBudget:
    allowed_error = 1.0 - target
    total_minutes = window.total_seconds() / 60
    error_rate = 1.0 - current_sli

    consumed = error_rate / allowed_error if allowed_error > 0 else 0.0
    remaining_minutes = (1.0 - consumed) * allowed_error * total_minutes
    burn_rate = error_rate / allowed_error if allowed_error > 0 else 0.0

    ttd: Optional[timedelta] = None
    if burn_rate > 0:
        minutes_left = ((1.0 - consumed) * total_minutes) / burn_rate
        if minutes_left > 0:
            ttd = timedelta(minutes=minutes_left)

    return ErrorBudget(
        slo_name=name,
        target=target,
        allowed_error_rate=allowed_error,
        total_minutes=total_minutes,
        current_sli=current_sli,
        error_rate=error_rate,
        consumed_fraction=consumed,
        remaining_minutes=remaining_minutes,
        burn_rate=burn_rate,
        ttd=ttd,
    )


class SLOCalculator:
    def __init__(self, datasource) -> None:
        self._ds = datasource

    def evaluate(self, definition: SLODefinition) -> ComplianceResult:
        definition.validate()

        now = datetime.now(tz=timezone.utc)
        start = now - definition.window

        sli_value: float

        if definition.sli.type == SLIType.RATIO:
            good = self._ds.query_range(definition.sli.good_query, start, now)
            total = self._ds.query_range(definition.sli.total_query, start, now)
            if total == 0:
                raise ValueError(f"No traffic observed for SLO '{definition.name}'")
            sli_value = good / total

        elif definition.sli.type == SLIType.LATENCY:
            current_percentile = self._ds.query_instant(definition.sli.query)
            sli_value = 1.0 if current_percentile <= definition.sli.threshold else 0.0

        else:
            raise ValueError(f"Unsupported SLI type: {definition.sli.type}")

        budget = _calculate_budget(
            definition.name,
            definition.target,
            definition.window,
            sli_value,
        )

        return ComplianceResult(
            definition=definition,
            sli_result=SLIResult(value=sli_value, window=definition.window),
            error_budget=budget,
            compliant=sli_value >= definition.target,
        )

    def evaluate_all(
        self, definitions: list[SLODefinition]
    ) -> list[tuple[ComplianceResult | None, Exception | None]]:
        results = []
        for d in definitions:
            try:
                results.append((self.evaluate(d), None))
            except Exception as exc:
                results.append((None, exc))
        return results
