from __future__ import annotations

import json
from abc import ABC, abstractmethod
from datetime import datetime, timezone

import requests

from ..models import ComplianceResult


class Notifier(ABC):
    @abstractmethod
    def send(self, results: list[ComplianceResult]) -> None: ...


class SlackNotifier(Notifier):
    def __init__(self, webhook_url: str) -> None:
        self._webhook = webhook_url

    def send(self, results: list[ComplianceResult]) -> None:
        blocks = [
            {
                "type": "header",
                "text": {"type": "plain_text", "text": "SLO Status Report"},
            }
        ]

        for r in results:
            eb = r.error_budget
            status_emoji = ":white_check_mark:" if r.compliant else ":rotating_light:"
            if r.compliant and eb.burn_rate > 2:
                status_emoji = ":warning:"

            blocks.append({
                "type": "section",
                "fields": [
                    {"type": "mrkdwn", "text": f"*{r.definition.name}*"},
                    {"type": "mrkdwn", "text": f"{status_emoji} SLI: `{r.sli_result.value:.4%}`"},
                    {"type": "mrkdwn", "text": f"Target: `{r.definition.target:.3%}`"},
                    {"type": "mrkdwn", "text": f"Budget remaining: `{eb.remaining_percent:.1f}%`"},
                    {"type": "mrkdwn", "text": f"Burn rate: `{eb.burn_rate:.2f}x`"},
                    {"type": "mrkdwn", "text": f"TTD: `{_fmt_ttd(eb.ttd)}`"},
                ],
            })
            blocks.append({"type": "divider"})

        payload = {
            "text": "SLO Status Report",
            "blocks": blocks,
            "username": "SLO Toolkit",
            "icon_emoji": ":chart_with_upwards_trend:",
        }
        resp = requests.post(self._webhook, json=payload, timeout=10)
        resp.raise_for_status()


class PagerDutyNotifier(Notifier):
    def __init__(self, routing_key: str) -> None:
        self._key = routing_key
        self._endpoint = "https://events.pagerduty.com/v2/enqueue"

    def send(self, results: list[ComplianceResult]) -> None:
        for r in results:
            if r.compliant and r.error_budget.burn_rate <= 2:
                continue

            severity = "critical" if not r.compliant else "warning"
            payload = {
                "routing_key": self._key,
                "event_action": "trigger",
                "dedup_key": f"slo-{r.definition.name}",
                "payload": {
                    "summary": (
                        f"SLO '{r.definition.name}' — "
                        f"burn rate {r.error_budget.burn_rate:.1f}x, "
                        f"budget {r.error_budget.remaining_percent:.0f}% remaining"
                    ),
                    "severity": severity,
                    "source": "slo-toolkit",
                    "timestamp": datetime.now(tz=timezone.utc).isoformat(),
                    "custom_details": {
                        "sli": f"{r.sli_result.value:.4%}",
                        "target": f"{r.definition.target:.3%}",
                        "burn_rate": f"{r.error_budget.burn_rate:.2f}x",
                        "ttd": _fmt_ttd(r.error_budget.ttd),
                    },
                },
            }
            resp = requests.post(self._endpoint, json=payload, timeout=10)
            resp.raise_for_status()


class OpsGenieNotifier(Notifier):
    def __init__(self, api_key: str) -> None:
        self._key = api_key
        self._endpoint = "https://api.opsgenie.com/v2/alerts"

    def send(self, results: list[ComplianceResult]) -> None:
        for r in results:
            if r.compliant and r.error_budget.burn_rate <= 2:
                continue

            payload = {
                "message": (
                    f"SLO '{r.definition.name}' burn rate {r.error_budget.burn_rate:.1f}x"
                ),
                "alias": f"slo-{r.definition.name}",
                "priority": "P1" if not r.compliant else "P3",
                "details": {
                    "sli": f"{r.sli_result.value:.4%}",
                    "target": f"{r.definition.target:.3%}",
                    "budget_remaining": f"{r.error_budget.remaining_percent:.1f}%",
                    "burn_rate": f"{r.error_budget.burn_rate:.2f}x",
                },
            }
            resp = requests.post(
                self._endpoint,
                json=payload,
                headers={"Authorization": f"GenieKey {self._key}"},
                timeout=10,
            )
            resp.raise_for_status()


def _fmt_ttd(ttd) -> str:
    if ttd is None:
        return "∞"
    total_h = int(ttd.total_seconds() / 3600)
    if total_h >= 24:
        return f"{total_h // 24}d {total_h % 24}h"
    return f"{total_h}h {int((ttd.total_seconds() % 3600) / 60)}m"
