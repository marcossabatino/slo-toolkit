from __future__ import annotations

from dataclasses import dataclass, field
from datetime import timedelta
from enum import Enum
from typing import Optional


class SLIType(str, Enum):
    RATIO = "ratio"
    LATENCY = "latency"
    BOOL = "bool"


class DatasourceType(str, Enum):
    PROMETHEUS = "prometheus"
    DATADOG = "datadog"


@dataclass
class SLISpec:
    type: SLIType
    good_query: str = ""
    total_query: str = ""
    query: str = ""         # latency percentile query
    threshold: float = 0.0  # latency threshold in seconds


@dataclass
class DatasourceConfig:
    type: DatasourceType
    url: str = ""
    api_key: str = ""
    app_key: str = ""


@dataclass
class BurnRateThreshold:
    short_window: str      # e.g. "1h"
    long_window: str       # e.g. "6h"
    threshold: float       # burn-rate multiplier
    severity: str = "page" # "page" | "ticket"


@dataclass
class AlertConfig:
    burn_rates: list[BurnRateThreshold] = field(default_factory=list)


@dataclass
class SLODefinition:
    name: str
    target: float          # 0.0–1.0
    window: timedelta
    sli: SLISpec
    datasource: DatasourceConfig
    alerts: AlertConfig = field(default_factory=AlertConfig)

    def error_budget_minutes(self) -> float:
        allowed = 1.0 - self.target
        return allowed * (self.window.total_seconds() / 60)

    def validate(self) -> None:
        if not self.name:
            raise ValueError("SLO name is required")
        if not (0 < self.target < 1):
            raise ValueError(f"target must be between 0 and 1, got {self.target}")
        if self.window.total_seconds() <= 0:
            raise ValueError("window must be positive")


@dataclass
class SLIResult:
    value: float
    good_count: float = 0.0
    total_count: float = 0.0
    window: Optional[timedelta] = None


@dataclass
class ErrorBudget:
    slo_name: str
    target: float
    allowed_error_rate: float
    total_minutes: float
    current_sli: float
    error_rate: float
    consumed_fraction: float
    remaining_minutes: float
    burn_rate: float
    ttd: Optional[timedelta]  # time to depletion

    @property
    def is_exhausted(self) -> bool:
        return self.consumed_fraction >= 1.0

    @property
    def remaining_percent(self) -> float:
        r = (1.0 - self.consumed_fraction) * 100
        return max(r, 0.0)


@dataclass
class ComplianceResult:
    definition: SLODefinition
    sli_result: SLIResult
    error_budget: ErrorBudget
    compliant: bool
