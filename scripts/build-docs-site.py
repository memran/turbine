#!/usr/bin/env python3
"""Render docs/*.md into browsable HTML under site/docs/ for GitHub Pages.

`docs/` stays the single source of truth. This script runs in the Pages
workflow before the site is staged, so the published docs cannot drift from
the Markdown. For local preview:

    pip install -r scripts/requirements-docs.txt
    python scripts/build-docs-site.py

Then serve `site/` with any static file server.
"""

from __future__ import annotations

import html
import pathlib
import re
import sys

try:
    import markdown
except ImportError:
    sys.exit("error: the `markdown` package is required (pip install -r scripts/requirements-docs.txt)")

ROOT = pathlib.Path(__file__).resolve().parent.parent
DOCS = ROOT / "docs"
SITE = ROOT / "site"
OUT = SITE / "docs"
BASE_URL = "https://memran.github.io/turbine"
GITHUB_BLOB = "https://github.com/memran/turbine/blob/main"
GITHUB_TREE = "https://github.com/memran/turbine/tree/main"

GUIDE_ORDER = ["index.md", "installation.md", "quick-start.md", "architecture.md"]

MODULE_ORDER = [
    "core.md",
    "http.md",
    "lua-runtime.md",
    "database.md",
    "migrations.md",
    "config.md",
    "auth.md",
    "cache.md",
    "queue.md",
    "scheduler.md",
    "events.md",
    "views.md",
    "cli.md",
    "logging.md",
    "metrics.md",
    "ai.md",
    "email.md",
    "pkgbridge.md",
]

USER_ORDER = [
    "getting-started.md",
    "project-structure.md",
    "routing.md",
    "controllers.md",
    "request.md",
    "response.md",
    "models.md",
    "middleware.md",
    "views.md",
    "jobs.md",
    "events.md",
    "commands.md",
    "configuration.md",
    "globals.md",
    "json.md",
    "logging.md",
]

DEV_ORDER = [
    "architecture.md",
    "app-lifecycle.md",
    "http-server.md",
    "lua-engine.md",
    "database.md",
    "configuration.md",
    "middleware.md",
    "templates.md",
    "cache.md",
    "queue.md",
    "scheduler.md",
    "auth.md",
    "events.md",
    "ai-gateway.md",
    "cli.md",
]

TUTORIAL_ORDER = ["index.md", "build-a-task-api.md", "crud.md"]

GROUPS = [
    ("Guides", ["index.md", "installation.md", "quick-start.md", "architecture.md"]),
    ("Modules", ["modules/*.md"]),
    ("Lua Guide", ["user-guide/*.md"]),
    ("Engine Guide", ["developer-guide/*.md"]),
    ("Tutorials", ["tutorials/*.md"]),
]

MD_LINK = re.compile(r"\]\(([^)]+)\)")

PAGE_TEMPLATE = """<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{title} — Turbine Docs</title>
  <meta name="description" content="{description}">
  <link rel="canonical" href="{canonical}">
  <link rel="icon" href="data:image/svg+xml,<svg xmlns=%22http://www.w3.org/2000/svg%22 viewBox=%220 0 100 100%22><text y=%22.9em%22 font-size=%2290%22>⚙️</text></svg>">
  <link rel="stylesheet" href="{assets}/docs.css">
</head>
<body>
  <a class="skip-link" href="#main">Skip to content</a>
  <header class="docs-header">
    <div class="docs-header-inner">
      <a class="docs-brand" href="{home}" aria-label="Turbine home">
        <span class="docs-mark">T</span>
        <span>Turbine</span>
        <span class="docs-badge">Docs</span>
      </a>
      <nav class="docs-nav" aria-label="Main">
        <a href="{home}">Home</a>
        <a href="{docs_root}">Docs</a>
        <a href="https://github.com/memran/turbine">GitHub</a>
      </nav>
    </div>
  </header>
  <div class="docs-shell">
    <aside class="docs-side" aria-label="Documentation pages">
      <input class="docs-filter" type="search" placeholder="Filter pages…" aria-label="Filter pages">
      {sidebar}
    </aside>
    <main id="main" class="docs-main">
      <nav class="docs-crumb" aria-label="Breadcrumb">{crumb}</nav>
      <article class="docs-article">{body}</article>
      <footer class="docs-foot">
        <p>Generated from <a href="{source_url}">{source}</a> — Markdown is the single source of truth.</p>
      </footer>
    </main>
  </div>
  <script>
  (function () {{
    var input = document.querySelector(".docs-filter");
    if (!input) return;
    input.addEventListener("input", function () {{
      var q = input.value.toLowerCase();
      document.querySelectorAll(".docs-side a").forEach(function (a) {{
        a.style.display = a.textContent.toLowerCase().includes(q) ? "" : "none";
      }});
      document.querySelectorAll(".docs-side h3").forEach(function (h) {{
        var any = false;
        var el = h.nextElementSibling;
        while (el && el.tagName !== "H3") {{
          if (el.tagName === "A" && el.style.display !== "none") any = true;
          el = el.nextElementSibling;
        }}
        h.style.display = any ? "" : "none";
      }});
    }});
  }})();
  </script>
</body>
</html>
"""


def convert_links(text: str, source: pathlib.Path) -> str:
    """Rewrite relative .md links to .html; escaping docs/ links go to GitHub."""

    def fix(match: re.Match[str]) -> str:
        target = match.group(1)
        if target.startswith(("http://", "https://", "#", "mailto:")):
            return match.group(0)
        path, sep, anchor = target.partition("#")
        if not path.endswith(".md"):
            return match.group(0)
        resolved = (source.parent / path).resolve()
        try:
            resolved.relative_to(DOCS)
        except ValueError:
            repo_rel = resolved.relative_to(ROOT).as_posix()
            return f"]({GITHUB_BLOB}/{repo_rel}{sep}{anchor})"
        return f"]({path[:-3]}.html{sep}{anchor})"

    return MD_LINK.sub(fix, text)


def title_of(source: pathlib.Path, fallback: str = "") -> str:
    for line in source.read_text(encoding="utf-8").splitlines():
        if line.startswith("# "):
            return line[2:].strip().strip("`")
    return fallback or source.stem


def blurb_of(source: pathlib.Path) -> str:
    """First prose paragraph after the H1, used for index descriptions."""
    lines = source.read_text(encoding="utf-8").splitlines()
    for i, line in enumerate(lines):
        if line.startswith("# "):
            for rest in lines[i + 1:]:
                text = rest.strip()
                if text and not text.startswith(("#", "```", "|", "-", "*", ">", "[", "!")):
                    text = re.sub(r"\*\*(.*?)\*\*", r"\1", text)
                    text = re.sub(r"\*(.*?)\*", r"\1", text)
                    return text.replace("`", "")
            break
    return ""


def convert_page(source: pathlib.Path) -> str:
    text = convert_links(source.read_text(encoding="utf-8"), source)
    return markdown.markdown(
        text,
        extensions=["fenced_code", "tables", "toc", "sane_lists"],
        extension_configs={"toc": {"permalink": False}},
    )


def source_rel(source: pathlib.Path) -> str:
    return source.relative_to(DOCS).as_posix()


def crumb(source: pathlib.Path, depth: int, canonical: bool = False) -> str:
    parts = source.relative_to(DOCS).with_suffix("").parts
    root = "/".join([".."] * depth + ["index.html"])
    trail = [f'<a href="{root}">Docs</a>']
    if canonical:
        trail.append("Tutorials")
    for part in parts[:-1]:
        label = {
            "modules": "Modules",
            "user-guide": "Lua Guide",
            "developer-guide": "Engine Guide",
            "tutorials": "Tutorials",
        }.get(part, part.replace("-", " ").title())
        trail.append(html.escape(label))
    if parts[-1] != "index" or not trail[1:]:
        trail.append(html.escape(title_of(source)))
    return " / ".join(trail)


def collect_pages() -> list[tuple[str, pathlib.Path, pathlib.Path]]:
    pages: list[tuple[str, pathlib.Path, pathlib.Path]] = []
    for group, patterns in GROUPS:
        for pattern in patterns:
            for source in sorted(DOCS.glob(pattern)):
                if not source.is_file():
                    continue
                rel = source.relative_to(DOCS).with_suffix(".html")
                if any(existing[2] == rel for existing in pages):
                    continue
                pages.append((group, source, rel))
    return pages


def order_key(item: tuple[str, pathlib.Path, pathlib.Path]):
    group, source, _rel = item
    name = source.name
    if group == "Guides":
        try:
            return (0, GUIDE_ORDER.index(name))
        except ValueError:
            return (0, len(GUIDE_ORDER), name)
    if group == "Modules":
        try:
            return (1, MODULE_ORDER.index(name))
        except ValueError:
            return (1, len(MODULE_ORDER), name)
    if group == "Lua Guide":
        try:
            return (2, USER_ORDER.index(name))
        except ValueError:
            return (2, len(USER_ORDER), name)
    if group == "Engine Guide":
        try:
            return (3, DEV_ORDER.index(name))
        except ValueError:
            return (3, len(DEV_ORDER), name)
    if group == "Tutorials":
        try:
            return (4, TUTORIAL_ORDER.index(name))
        except ValueError:
            return (4, len(TUTORIAL_ORDER), name)
    return (5, name)


def sidebar(pages: list[tuple[str, pathlib.Path, pathlib.Path]], current: pathlib.Path, depth: int) -> str:
    prefix = "".join(["../"] * depth)
    out: list[str] = []
    last_group = None
    for group, source, rel in sorted(pages, key=order_key):
        if group != last_group:
            out.append(f"<h3>{html.escape(group)}</h3>")
            last_group = group
        title = html.escape(title_of(source, rel.stem))
        cls = ' aria-current="page"' if rel == current else ""
        href = f"{prefix}{rel.as_posix()}"
        if rel.as_posix() == "index.html":
            href = f"{prefix}index.html"
        out.append(f'<a href="{href}"{cls}>{title}</a>')
    return "\n      ".join(out)


def render_page(
    source: pathlib.Path,
    rel: pathlib.Path,
    pages: list[tuple[str, pathlib.Path, pathlib.Path]],
    current: pathlib.Path,
    canonical: str | None = None,
) -> str:
    depth = len(rel.parts) - 1
    assets = "/".join([".."] * (depth + 1)) + "/assets"
    home = "/".join([".."] * (depth + 1)) + "/"
    docs_root = ("/".join([".."] * depth) + "/") if depth else "./"
    desc = blurb_of(source) or f"Turbine documentation: {title_of(source)}."
    if canonical is None:
        canonical = "docs/" if rel.as_posix() == "index.html" else "docs/" + rel.as_posix()
    return PAGE_TEMPLATE.format(
        title=html.escape(title_of(source, rel.stem)),
        description=html.escape(desc),
        canonical=f"{BASE_URL}/{canonical}",
        assets=assets,
        home=home,
        docs_root=docs_root,
        sidebar=sidebar(pages, current, depth),
        crumb=crumb(source, depth),
        body=convert_page(source),
        source=f"docs/{source_rel(source)}",
        source_url=f"{GITHUB_BLOB}/docs/{source_rel(source)}",
    )


def write_group_indexes(pages: list[tuple[str, pathlib.Path, pathlib.Path]]) -> None:
    # Auto-generated module index (there is no curated modules/index.md).
    members = sorted(
        ((source, rel) for group, source, rel in pages if group == "Modules"),
        key=lambda pair: order_key(("Modules", pair[0], pair[1])),
    )
    if members:
        items = "\n".join(
            f'<li><a href="{rel.name}">{html.escape(title_of(source, rel.stem))}</a>'
            + (f" — {html.escape(blurb_of(source))}" if blurb_of(source) else "")
            + "</li>"
            for source, rel in members
        )
        body = f"<h1>Modules</h1>\n<p>One page per Turbine module, with the public Lua and Go APIs plus usage examples.</p>\n<ul>\n{items}\n</ul>"
        index_rel = pathlib.Path("modules/index.html")
        (OUT / index_rel).write_text(
            PAGE_TEMPLATE.format(
                title="Modules",
                description="Turbine module reference: HTTP, Lua runtime, database, auth, queue, scheduler and more.",
                canonical=f"{BASE_URL}/docs/modules/",
                assets="../../assets",
                home="../../",
                docs_root="../",
                sidebar=sidebar(pages, index_rel, 1),
                crumb='<a href="../index.html">Docs</a> / Modules',
                body=body,
                source="(generated index)",
                source_url=f"{GITHUB_TREE}/docs/modules",
            ),
            encoding="utf-8",
        )


def write_sitemap(pages: list[tuple[str, pathlib.Path, pathlib.Path]]) -> None:
    urls = [
        f"  <url>\n    <loc>{BASE_URL}/</loc>\n    <changefreq>weekly</changefreq>\n    <priority>1.0</priority>\n  </url>",
        f"  <url>\n    <loc>{BASE_URL}/docs/</loc>\n    <changefreq>weekly</changefreq>\n    <priority>1.0</priority>\n  </url>",
    ]
    for _group, _source, rel in sorted(pages, key=lambda p: p[2].as_posix()):
        if rel.as_posix() == "index.html":
            continue
        canonical = "docs/" + rel.as_posix()
        if rel.as_posix().endswith("/index.html"):
            canonical = "docs/" + rel.as_posix()[: -len("index.html")]
        urls.append(
            f"  <url>\n    <loc>{BASE_URL}/{canonical}</loc>\n"
            f"    <changefreq>monthly</changefreq>\n    <priority>0.8</priority>\n  </url>"
        )
    (SITE / "sitemap.xml").write_text(
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n'
        + "\n".join(urls)
        + "\n</urlset>\n",
        encoding="utf-8",
    )


def main() -> None:
    pages = collect_pages()
    if not pages:
        sys.exit("error: no Markdown files found under docs/")

    for _group, _source, rel in pages:
        (OUT / rel).parent.mkdir(parents=True, exist_ok=True)

    for _group, source, rel in pages:
        (OUT / rel).write_text(render_page(source, rel, pages, rel), encoding="utf-8")

    write_group_indexes(pages)
    write_sitemap(pages)
    print(f"docs site: {len(pages)} pages -> {OUT}")


if __name__ == "__main__":
    main()
