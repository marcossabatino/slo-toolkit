# sre-slo-toolkit

A polyglot library for calculating SLOs, SLIs, and error budgets from Prometheus or Datadog metrics. Includes automatic report generation and multi-channel alerting.

## Architecture

The toolkit is split into two layers:

- **Go core** — high-performance SLI/SLO calculation engine with a typed datasource interface
- **Python SDK** — config loading, CLI, report generation (HTML/PDF/Markdown), and alert notifications

```
sre-slo-toolkit/
├── go/
│   ├── pkg/sli/           # SLI types: ratio, latency, window
│   ├── pkg/slo/           # SLO definition, calculator, error budget
│   ├── pkg/datasource/    # Prometheus and Datadog clients
│   ├── pkg/alert/         # Multi-window burn-rate alerts, TTD forecast
│   ├── pkg/config/        # YAML config loader
│   └── cmd/slo-engine/    # Standalone CLI binary
└── python/
    ├── slo_toolkit/       # Models, calculator, datasources, reports, alerts
    ├── cli/               # Click CLI: check, budget, alerts, report, notify
    └── tests/             # 26 unit tests
```

---

## Concepts

### SLI (Service Level Indicator)

Measurable proxy for service health. Two types are supported:

**Ratio** — fraction of good events over total events:
```
SLI = good_events / total_events
```

**Latency** — binary check whether the current percentile is within threshold:
```
SLI = 1.0 if p99_latency <= threshold else 0.0
```

### SLO (Service Level Objective)

A target compliance rate over a rolling window:
```
SLO: SLI >= 99.9% over the last 30 days
```

### Error Budget

The allowed failure margin derived from the SLO target:
```
allowed_error_rate = 1 - target              # 0.1% for a 99.9% SLO
budget_consumed    = error_rate / allowed    # fraction of budget used
burn_rate          = error_rate / allowed    # how fast budget is depleting
TTD                = remaining_budget / burn_rate  # time to full depletion
```

### Burn Rate Alerts (Google SRE Book)

Multi-window burn-rate alerts use two time windows simultaneously. The short window detects fast burns quickly; the long window suppresses false positives from momentary spikes. Both must exceed the threshold for the alert to fire.

| Short window | Long window | Burn rate | Budget consumed | Severity |
|---|---|---|---|---|
| 1h | 5m | 14.4x | ~2% in 1h | page |
| 6h | 30m | 6.0x | ~5% in 6h | page |
| 72h | 6h | 3.0x | ~10% in 3d | ticket |
| 144h | 24h | 1.0x | ~10% in 6d | ticket |

---

## Configuration

SLOs are defined in a YAML file:

```yaml
slos:
  - name: api-availability
    target: 0.999          # 99.9%
    window: 30d
    sli:
      type: ratio
      good: 'sum(rate(http_requests_total{job="api",status!~"5.."}[5m]))'
      total: 'sum(rate(http_requests_total{job="api"}[5m]))'
    datasource:
      type: prometheus
      url: http://prometheus:9090
    alerts:
      burn_rate:
        - short_window: 1h
          long_window: 5m
          threshold: 14.4
          severity: page
        - short_window: 6h
          long_window: 30m
          threshold: 6.0
          severity: page

  - name: payment-latency-p99
    target: 0.995          # 99.5% of requests under 300ms
    window: 28d
    sli:
      type: latency
      query: 'histogram_quantile(0.99, sum(rate(http_request_duration_seconds_bucket{job="payment-api"}[5m])) by (le))'
      threshold: 0.3       # 300ms
    datasource:
      type: prometheus
      url: http://prometheus:9090

  - name: checkout-availability
    target: 0.9999         # 99.99%
    window: 30d
    sli:
      type: ratio
      good: 'sum(rate(checkout_requests_total{status="success"}[5m]))'
      total: 'sum(rate(checkout_requests_total[5m]))'
    datasource:
      type: datadog
      api_key: "${DD_API_KEY}"
      app_key: "${DD_APP_KEY}"
```

See [`configs/example.yaml`](configs/example.yaml) for the full reference.

---

## Python SDK

### Installation

```bash
cd python
pip install -e .
```

### CLI usage

```bash
# Check compliance for all SLOs
slo-toolkit --config configs/example.yaml check

# Detailed error budget breakdown
slo-toolkit --config configs/example.yaml budget

# Show which burn-rate alerts are firing
slo-toolkit --config configs/example.yaml alerts

# Generate reports
slo-toolkit --config configs/example.yaml report --format html --out ./reports/
slo-toolkit --config configs/example.yaml report --format markdown --out ./reports/
slo-toolkit --config configs/example.yaml report --format pdf --out ./reports/

# Send notifications
slo-toolkit --config configs/example.yaml notify \
  --slack-webhook $SLACK_WEBHOOK_URL \
  --pagerduty-key $PAGERDUTY_ROUTING_KEY
```

Example `check` output:

```
╭──────────────────────────┬─────────┬────────────┬──────────────────┬────────────┬──────────╮
│ Name                     │ Target  │ SLI        │ Budget Remaining │ Burn Rate  │ Status   │
├──────────────────────────┼─────────┼────────────┼──────────────────┼────────────┼──────────┤
│ api-availability         │ 99.900% │ 99.8700%   │ 0.0%             │ 14.00x     │ BREACHED │
│ payment-latency-p99      │ 99.500% │ 99.6100%   │ 78.4%            │ 0.28x      │ OK       │
│ checkout-availability    │ 99.990% │ 99.9950%   │ 50.0%            │ 0.50x      │ OK       │
╰──────────────────────────┴─────────┴────────────┴──────────────────┴────────────┴──────────╯
```

### Programmatic usage

```python
from datetime import timedelta
from slo_toolkit import SLOCalculator, SLODefinition, SLISpec, SLIType, DatasourceConfig, DatasourceType
from slo_toolkit.datasource import PrometheusClient

slo = SLODefinition(
    name="api-availability",
    target=0.999,
    window=timedelta(days=30),
    sli=SLISpec(
        type=SLIType.RATIO,
        good_query='sum(rate(http_requests_total{status!~"5.."}[5m]))',
        total_query='sum(rate(http_requests_total[5m]))',
    ),
    datasource=DatasourceConfig(
        type=DatasourceType.PROMETHEUS,
        url="http://prometheus:9090",
    ),
)

ds = PrometheusClient("http://prometheus:9090")
calc = SLOCalculator(ds)
result = calc.evaluate(slo)

print(f"SLI:              {result.sli_result.value:.4%}")
print(f"Compliant:        {result.compliant}")
print(f"Budget remaining: {result.error_budget.remaining_percent:.1f}%")
print(f"Burn rate:        {result.error_budget.burn_rate:.2f}x")
print(f"TTD:              {result.error_budget.ttd}")
```

### Generating reports

```python
from slo_toolkit.reports import render_html, render_markdown, render_pdf

# HTML report
html = render_html(results, title="Weekly SLO Review")
Path("report.html").write_text(html)

# Markdown for wikis / GitHub
md = render_markdown(results)
Path("report.md").write_text(md)

# PDF
render_pdf(results, "report.pdf")
```

### Notifications

```python
from slo_toolkit.alerts import SlackNotifier, PagerDutyNotifier, OpsGenieNotifier

SlackNotifier("https://hooks.slack.com/...").send(results)
PagerDutyNotifier("routing-key").send(results)
OpsGenieNotifier("api-key").send(results)
```

---

## Go CLI

### Build

```bash
cd go
go build -o slo-engine ./cmd/slo-engine
```

### Usage

```bash
# Check compliance
./slo-engine --config ../configs/example.yaml check

# JSON output for pipeline integration
./slo-engine --config ../configs/example.yaml check --output json

# Detailed budget breakdown
./slo-engine --config ../configs/example.yaml budget

# Burn-rate alert status
./slo-engine --config ../configs/example.yaml alerts
```

---

## Running tests

**Python:**

```bash
cd python
pip install -e ".[dev]"
pytest
```

**Go:**

```bash
cd go
go test ./...
```

---

## Supported datasources

| Backend | Instant query | Range query |
|---|---|---|
| Prometheus | `/api/v1/query` | `increase()` over window |
| Datadog | Metrics API v1 | Metrics API v1 `from/to` |

---

## Notification channels

| Channel | Trigger condition |
|---|---|
| Slack | All results (status summary) |
| PagerDuty | Non-compliant or burn rate > 2x |
| OpsGenie | Non-compliant or burn rate > 2x |
