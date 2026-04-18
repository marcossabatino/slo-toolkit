from datetime import timedelta
from unittest.mock import MagicMock

from slo_toolkit.models import (
    ComplianceResult,
    DatasourceConfig,
    DatasourceType,
    ErrorBudget,
    SLIResult,
    SLISpec,
    SLIType,
    SLODefinition,
)
from slo_toolkit.reports import render_html, render_markdown


def _make_result(name="api", compliant=True, burn_rate=0.5):
    slo = SLODefinition(
        name=name,
        target=0.999,
        window=timedelta(days=30),
        sli=SLISpec(type=SLIType.RATIO, good_query="", total_query=""),
        datasource=DatasourceConfig(type=DatasourceType.PROMETHEUS),
    )
    eb = ErrorBudget(
        slo_name=name,
        target=0.999,
        allowed_error_rate=0.001,
        total_minutes=43200,
        current_sli=0.9995 if compliant else 0.998,
        error_rate=0.0005 if compliant else 0.002,
        consumed_fraction=0.5 if compliant else 2.0,
        remaining_minutes=21.6 if compliant else 0,
        burn_rate=burn_rate,
        ttd=timedelta(days=15) if compliant else None,
    )
    return ComplianceResult(
        definition=slo,
        sli_result=SLIResult(value=eb.current_sli),
        error_budget=eb,
        compliant=compliant,
    )


class TestHTMLReport:
    def test_contains_slo_name(self):
        html = render_html([_make_result("my-slo")])
        assert "my-slo" in html

    def test_ok_card_class(self):
        html = render_html([_make_result(compliant=True, burn_rate=0.3)])
        assert 'class="slo-card ok"' in html

    def test_breached_card_class(self):
        html = render_html([_make_result(compliant=False, burn_rate=20.0)])
        assert 'class="slo-card breached"' in html

    def test_warning_card_class(self):
        html = render_html([_make_result(compliant=True, burn_rate=5.0)])
        assert 'class="slo-card warning"' in html

    def test_multiple_slos(self):
        results = [_make_result("slo-a"), _make_result("slo-b")]
        html = render_html(results)
        assert "slo-a" in html
        assert "slo-b" in html


class TestMarkdownReport:
    def test_contains_slo_name(self):
        md = render_markdown([_make_result("my-slo")])
        assert "my-slo" in md

    def test_contains_ok_status(self):
        md = render_markdown([_make_result(compliant=True, burn_rate=0.3)])
        assert "OK" in md

    def test_contains_breached_status(self):
        md = render_markdown([_make_result(compliant=False)])
        assert "BREACHED" in md
