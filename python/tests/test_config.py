import textwrap
from pathlib import Path

import pytest

from slo_toolkit.config import _parse_window, load
from slo_toolkit.models import DatasourceType, SLIType


class TestParseWindow:
    def test_days(self):
        from datetime import timedelta
        assert _parse_window("30d") == timedelta(days=30)

    def test_hours(self):
        from datetime import timedelta
        assert _parse_window("24h") == timedelta(hours=24)

    def test_weeks(self):
        from datetime import timedelta
        assert _parse_window("4w") == timedelta(weeks=4)

    def test_invalid_unit(self):
        with pytest.raises(ValueError):
            _parse_window("10x")


SAMPLE_YAML = textwrap.dedent("""\
    slos:
      - name: api-availability
        target: 0.999
        window: 30d
        sli:
          type: ratio
          good: 'rate(http_requests_total{status!~"5.."}[5m])'
          total: 'rate(http_requests_total[5m])'
        datasource:
          type: prometheus
          url: http://prometheus:9090
        alerts:
          burn_rate:
            - short_window: 1h
              long_window: 5m
              threshold: 14.4
              severity: page
""")


class TestLoadConfig:
    def test_load_sample(self, tmp_path):
        cfg_file = tmp_path / "slos.yaml"
        cfg_file.write_text(SAMPLE_YAML)
        defs = load(cfg_file)
        assert len(defs) == 1
        d = defs[0]
        assert d.name == "api-availability"
        assert d.target == 0.999
        assert d.sli.type == SLIType.RATIO
        assert d.datasource.type == DatasourceType.PROMETHEUS
        assert len(d.alerts.burn_rates) == 1
        assert d.alerts.burn_rates[0].threshold == 14.4

    def test_window_parsed(self, tmp_path):
        from datetime import timedelta
        cfg_file = tmp_path / "slos.yaml"
        cfg_file.write_text(SAMPLE_YAML)
        defs = load(cfg_file)
        assert defs[0].window == timedelta(days=30)
