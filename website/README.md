# Daemonitor Documentation Website

This directory contains the [Zensical](https://zensical.org/) documentation workspace for [Daemonitor](https://github.com/cdsap/daemonitor) — local process monitoring and runtime diagnostics for build-related processes — published to `https://cdsap.github.io/daemonitor/`.

It is isolated from the Gradle (Kotlin/JVM) and Go (`cored/`) application builds.

## Prerequisites

- [uv](https://docs.astral.sh/uv/) (Python package and project manager)
- Python 3.12+ (managed automatically by `uv` if needed)

## Local development

Install dependencies from the lockfile and start the live-reloading preview server:

```bash
cd website
uv sync --locked
uv run python scripts/sync_release.py
uv run zensical serve
```

## Production build

Build the static site into `website/build/` (gitignored):

```bash
cd website
uv sync --locked
uv run python scripts/sync_release.py
uv run zensical build --clean
```

## Validation

Run the documentation validation script (checks internal links, asset references, CLI command sync against `cored/internal/command/command.go`, process type sync against `cored/internal/poll/`, MCP tool sync, and legacy redirect targets):

```bash
python3 website/scripts/validate_docs.py
```

## Structure

- `pyproject.toml` / `uv.lock` — Pinned Zensical dependency and lockfile.
- `zensical.toml` — Site metadata, navigation, theme, palettes, and Markdown extensions.
- `content/` — Markdown documentation pages, stylesheets, legacy redirects, and static assets.
- `scripts/` — Documentation validation and reference-sync verification scripts.
- `build/` — Generated static HTML output (not committed).

For detailed instructions on adding pages, updating navigation, and refreshing screenshots, see `content/development/documentation.md`.
