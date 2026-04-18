from datetime import timedelta
from unittest.mock import MagicMock

import pytest

from slo_toolkit import SLOCalculator, SLODefinition
from slo_toolkit.calculator import _calculate_budget
from slo_toolkit.models import (
    AlertConfig,
    DatasourceConfig,
    DatasourceType,
    SLISpec,
    SLIType,
)


def _make_slo(target=0.999, sli_type=SLIType.RATIO) -> SLODefinition:
    return SLODefinition(
        name="test-slo",
        target=target,
        window=timedelta(days=30),
        sli=SLISpec(
            type=sli_type,
            good_query="good",
            total_query="total",
        ),
        datasource=DatasourceConfig(type=DatasourceType.PROMETHEUS, url="http://prom:9090"),
    )


class TestCalculateBudget:
    def test_full_compliance_zero_burn(self):
        # SLI = 1.0 means zero errors → zero budget consumed.
        eb = _calculate_budget("slo", 0.999, timedelta(days=30), 1.0)
        assert eb.consumed_fraction == pytest.approx(0.0)
        assert eb.burn_rate == pytest.approx(0.0)

    def test_half_consumed(self):
        eb = _calculate_budget("slo", 0.999, timedelta(days=30), 0.9995)
        assert eb.consumed_fraction == pytest.approx(0.5, abs=0.001)

    def test_exhausted(self):
        eb = _calculate_budget("slo", 0.999, timedelta(days=30), 0.998)
        assert eb.is_exhausted

    def test_burn_rate_14x(self):
        eb = _calculate_budget("slo", 0.999, timedelta(days=30), 1.0 - 0.0144)
        assert eb.burn_rate == pytest.approx(14.4, abs=0.1)

    def test_ttd_set_when_burning(self):
        # 50% budget consumed at 0.5x burn rate → TTD is in the future.
        eb = _calculate_budget("slo", 0.999, timedelta(days=30), 0.9995)
        assert eb.ttd is not None
        assert eb.ttd.total_seconds() > 0

    def test_remaining_percent_clamp(self):
        eb = _calculate_budget("slo", 0.999, timedelta(days=30), 0.990)
        assert eb.remaining_percent == 0.0


class TestSLOCalculator:
    def _make_ds(self, good=99_900, total=100_000):
        ds = MagicMock()
        ds.query_range.side_effect = [good, total]
        return ds

    def test_compliant_slo(self):
        ds = self._make_ds(good=99_900, total=100_000)
        calc = SLOCalculator(ds)
        result = calc.evaluate(_make_slo())
        assert result.compliant
        assert result.sli_result.value == pytest.approx(0.999)

    def test_breached_slo(self):
        ds = self._make_ds(good=99_700, total=100_000)
        calc = SLOCalculator(ds)
        result = calc.evaluate(_make_slo())
        assert not result.compliant

    def test_zero_traffic_raises(self):
        ds = MagicMock()
        ds.query_range.side_effect = [0, 0]
        calc = SLOCalculator(ds)
        with pytest.raises(ValueError, match="No traffic"):
            calc.evaluate(_make_slo())

    def test_evaluate_all_collects_errors(self):
        ds = MagicMock()
        ds.query_range.side_effect = RuntimeError("network error")
        calc = SLOCalculator(ds)
        pairs = calc.evaluate_all([_make_slo()])
        assert len(pairs) == 1
        result, err = pairs[0]
        assert result is None
        assert isinstance(err, RuntimeError)

    def test_latency_sli_within_threshold(self):
        ds = MagicMock()
        ds.query_instant.return_value = 0.25  # 250ms — within 300ms threshold
        slo = SLODefinition(
            name="latency-slo",
            target=0.99,
            window=timedelta(days=30),
            sli=SLISpec(type=SLIType.LATENCY, query="histogram_quantile(0.99,...)", threshold=0.3),
            datasource=DatasourceConfig(type=DatasourceType.PROMETHEUS, url="http://prom:9090"),
        )
        result = SLOCalculator(ds).evaluate(slo)
        assert result.compliant
        assert result.sli_result.value == 1.0

    def test_latency_sli_above_threshold(self):
        ds = MagicMock()
        ds.query_instant.return_value = 0.55  # 550ms — above 300ms threshold
        slo = SLODefinition(
            name="latency-slo",
            target=0.99,
            window=timedelta(days=30),
            sli=SLISpec(type=SLIType.LATENCY, query="histogram_quantile(0.99,...)", threshold=0.3),
            datasource=DatasourceConfig(type=DatasourceType.PROMETHEUS, url="http://prom:9090"),
        )
        result = SLOCalculator(ds).evaluate(slo)
        assert not result.compliant
        assert result.sli_result.value == 0.0
