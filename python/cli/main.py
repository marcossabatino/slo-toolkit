from __future__ import annotations

import json
import sys
from pathlib import Path

import click
from tabulate import tabulate

from slo_toolkit import SLOCalculator, load_config
from slo_toolkit.datasource import DatadogClient, PrometheusClient
from slo_toolkit.models import DatasourceType


def _build_datasource(ds_cfg):
    if ds_cfg.type == DatasourceType.PROMETHEUS:
        return PrometheusClient(ds_cfg.url)
    if ds_cfg.type == DatasourceType.DATADOG:
        return DatadogClient(ds_cfg.api_key, ds_cfg.app_key)
    raise click.ClickException(f"Unknown datasource type: {ds_cfg.type}")


@click.group()
@click.option("--config", "-c", default="slos.yaml", show_default=True, help="SLO config file")
@click.pass_context
def cli(ctx, config):
    """SLO Toolkit — evaluate SLOs, view error budgets, and generate reports."""
    ctx.ensure_object(dict)
    ctx.obj["config"] = config


@cli.command()
@click.option("--output", "-o", default="table", type=click.Choice(["table", "json"]))
@click.pass_context
def check(ctx, output):
    """Evaluate all SLOs and print compliance status."""
    definitions = load_config(ctx.obj["config"])
    if not definitions:
        raise click.ClickException("No SLOs found in config")

    ds = _build_datasource(definitions[0].datasource)
    calc = SLOCalculator(ds)
    pairs = calc.evaluate_all(definitions)

    if output == "json":
        rows = []
        for result, err in pairs:
            if err:
                rows.append({"error": str(err)})
            else:
                eb = result.error_budget
                rows.append({
                    "name": result.definition.name,
                    "target": result.definition.target,
                    "sli": result.sli_result.value,
                    "compliant": result.compliant,
                    "budget_remaining_pct": eb.remaining_percent,
                    "burn_rate": eb.burn_rate,
                })
        click.echo(json.dumps(rows, indent=2))
        return

    table_rows = []
    for result, err in pairs:
        if err:
            table_rows.append([result.definition.name if result else "?", "ERROR", str(err), "", "", ""])
            continue
        eb = result.error_budget
        status = "OK"
        if not result.compliant:
            status = "BREACHED"
        elif eb.burn_rate > 2:
            status = "WARNING"

        table_rows.append([
            result.definition.name,
            f"{result.definition.target:.3%}",
            f"{result.sli_result.value:.4%}",
            f"{eb.remaining_percent:.1f}%",
            f"{eb.burn_rate:.2f}x",
            status,
        ])

    click.echo(tabulate(
        table_rows,
        headers=["Name", "Target", "SLI", "Budget Remaining", "Burn Rate", "Status"],
        tablefmt="rounded_outline",
    ))


@cli.command()
@click.pass_context
def budget(ctx):
    """Show detailed error budget breakdown."""
    definitions = load_config(ctx.obj["config"])
    ds = _build_datasource(definitions[0].datasource)
    calc = SLOCalculator(ds)
    pairs = calc.evaluate_all(definitions)

    for result, err in pairs:
        if err:
            click.echo(f"ERROR evaluating SLO: {err}", err=True)
            continue
        eb = result.error_budget
        click.echo(f"\n{'=' * 50}")
        click.echo(f"  {result.definition.name}")
        click.echo(f"{'=' * 50}")
        click.echo(f"  Target:              {result.definition.target:.3%}")
        click.echo(f"  Current SLI:         {result.sli_result.value:.4%}")
        click.echo(f"  Error rate:          {eb.error_rate:.4%}")
        click.echo(f"  Allowed error rate:  {eb.allowed_error_rate:.4%}")
        click.echo(f"  Budget consumed:     {eb.consumed_fraction * 100:.1f}%")
        click.echo(f"  Budget remaining:    {eb.remaining_percent:.1f}%  ({eb.remaining_minutes:.0f} min)")
        click.echo(f"  Burn rate:           {eb.burn_rate:.2f}x")
        ttd_str = _fmt_ttd(eb.ttd)
        click.echo(f"  Time to depletion:   {ttd_str}")


@cli.command()
@click.pass_context
def alerts(ctx):
    """Show burn-rate alert status for each SLO."""
    definitions = load_config(ctx.obj["config"])
    ds = _build_datasource(definitions[0].datasource)
    calc = SLOCalculator(ds)
    pairs = calc.evaluate_all(definitions)

    table_rows = []
    for result, err in pairs:
        if err or not result:
            continue
        for threshold in result.definition.alerts.burn_rates:
            firing = result.error_budget.burn_rate > threshold.threshold
            table_rows.append([
                result.definition.name,
                threshold.severity,
                f"{threshold.threshold:.1f}x",
                f"{result.error_budget.burn_rate:.2f}x",
                "FIRING" if firing else "ok",
            ])

    if table_rows:
        click.echo(tabulate(
            table_rows,
            headers=["SLO", "Severity", "Threshold", "Current Rate", "Status"],
            tablefmt="rounded_outline",
        ))
    else:
        click.echo("No burn-rate thresholds configured.")


@cli.command()
@click.option("--format", "-f", "fmt", default="html", type=click.Choice(["html", "markdown", "pdf"]))
@click.option("--out", "-o", default=".", help="Output directory or file path")
@click.option("--title", "-t", default="SLO Report")
@click.pass_context
def report(ctx, fmt, out, title):
    """Generate an SLO compliance report."""
    from slo_toolkit.reports import render_html, render_markdown, render_pdf

    definitions = load_config(ctx.obj["config"])
    ds = _build_datasource(definitions[0].datasource)
    calc = SLOCalculator(ds)

    results = []
    for result, err in calc.evaluate_all(definitions):
        if err:
            click.echo(f"WARNING: skipping SLO due to error: {err}", err=True)
        else:
            results.append(result)

    if not results:
        raise click.ClickException("No SLO results to report")

    out_path = Path(out)
    if out_path.is_dir():
        from datetime import datetime
        ts = datetime.now().strftime("%Y%m%d_%H%M%S")
        ext = "pdf" if fmt == "pdf" else ("md" if fmt == "markdown" else "html")
        out_path = out_path / f"slo_report_{ts}.{ext}"

    if fmt == "html":
        out_path.write_text(render_html(results, title))
    elif fmt == "markdown":
        out_path.write_text(render_markdown(results, title))
    elif fmt == "pdf":
        render_pdf(results, out_path, title)

    click.echo(f"Report written to {out_path}")


@cli.command()
@click.option("--slack-webhook", envvar="SLACK_WEBHOOK_URL")
@click.option("--pagerduty-key", envvar="PAGERDUTY_ROUTING_KEY")
@click.option("--opsgenie-key", envvar="OPSGENIE_API_KEY")
@click.pass_context
def notify(ctx, slack_webhook, pagerduty_key, opsgenie_key):
    """Send SLO status notifications to Slack, PagerDuty, or OpsGenie."""
    from slo_toolkit.alerts import OpsGenieNotifier, PagerDutyNotifier, SlackNotifier

    definitions = load_config(ctx.obj["config"])
    ds = _build_datasource(definitions[0].datasource)
    calc = SLOCalculator(ds)

    results = [r for r, e in calc.evaluate_all(definitions) if r and not e]

    notifiers = []
    if slack_webhook:
        notifiers.append(SlackNotifier(slack_webhook))
    if pagerduty_key:
        notifiers.append(PagerDutyNotifier(pagerduty_key))
    if opsgenie_key:
        notifiers.append(OpsGenieNotifier(opsgenie_key))

    if not notifiers:
        raise click.ClickException(
            "No notifier configured. Set SLACK_WEBHOOK_URL, PAGERDUTY_ROUTING_KEY, or OPSGENIE_API_KEY"
        )

    for n in notifiers:
        n.send(results)
        click.echo(f"Sent via {n.__class__.__name__}")


def _fmt_ttd(ttd) -> str:
    if ttd is None:
        return "∞"
    total_h = int(ttd.total_seconds() / 3600)
    if total_h >= 24:
        return f"{total_h // 24}d {total_h % 24}h"
    return f"{total_h}h {int((ttd.total_seconds() % 3600) / 60)}m"
