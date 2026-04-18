from __future__ import annotations

from datetime import datetime, timezone
from pathlib import Path

from jinja2 import Environment, FileSystemLoader

from ..models import ComplianceResult

_TEMPLATES_DIR = Path(__file__).parent / "templates"


def _env() -> Environment:
    env = Environment(
        loader=FileSystemLoader(str(_TEMPLATES_DIR)),
        autoescape=True,
    )
    env.filters["pct"] = lambda v: f"{v:.3%}"
    env.filters["fmt_float"] = lambda v, d=2: f"{v:.{d}f}"
    env.filters["fmt_ttd"] = _fmt_ttd
    return env


def render_html(results: list[ComplianceResult], title: str = "SLO Report") -> str:
    tmpl = _env().get_template("report.html.j2")
    return tmpl.render(
        results=results,
        title=title,
        generated_at=datetime.now(tz=timezone.utc).strftime("%Y-%m-%d %H:%M UTC"),
    )


def render_markdown(results: list[ComplianceResult], title: str = "SLO Report") -> str:
    tmpl = _env().get_template("report.md.j2")
    return tmpl.render(
        results=results,
        title=title,
        generated_at=datetime.now(tz=timezone.utc).strftime("%Y-%m-%d %H:%M UTC"),
    )


def render_pdf(results: list[ComplianceResult], output_path: str | Path, title: str = "SLO Report") -> None:
    try:
        from weasyprint import HTML
    except ImportError as exc:
        raise ImportError("weasyprint is required for PDF output: pip install weasyprint") from exc

    html = render_html(results, title)
    HTML(string=html).write_pdf(str(output_path))


def _fmt_ttd(ttd) -> str:
    if ttd is None:
        return "∞"
    total_h = int(ttd.total_seconds() / 3600)
    if total_h >= 24:
        return f"{total_h // 24}d {total_h % 24}h"
    return f"{total_h}h {int((ttd.total_seconds() % 3600) / 60)}m"
