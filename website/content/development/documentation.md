# Documentation development

The documentation website lives in `website/` and is built with [Zensical](https://zensical.org/) using `uv` for reproducible Python dependencies. You do **not** need to build the Desktop app or Go core to edit or preview documentation.

## Prerequisites

- [uv](https://docs.astral.sh/uv/)
- Python 3.12+ (automatically provisioned by `uv` if needed)

## Local preview

```bash
cd website
uv sync --locked
uv run python scripts/sync_release.py
uv run zensical serve
```

## Production build

```bash
cd website
uv sync --locked
uv run python scripts/sync_release.py
uv run zensical build --clean
```

Generated HTML is written to `website/build/` (gitignored and never committed).

## Adding or editing pages

1. Add or edit Markdown files under `website/content/`.
2. Register new pages in the explicit `nav` array in `website/zensical.toml`.
3. Keep reference documentation synchronized with the implementation—link from guides to reference pages rather than duplicating command tables or metric definitions.
4. Do **not** publish internal planning documents from `docs/plans/` or `docs/ideation/`.

## Validating documentation

Run the validation script from the repository root:

```bash
python3 website/scripts/validate_docs.py
```

This checks:

- All `zensical.toml` navigation entries exist.
- Internal Markdown links and image asset references resolve.
- CLI commands and options stay synchronized with `cored/internal/command/command.go`.
- Process types stay synchronized with `cored/internal/poll/`.
- MCP tool names stay synchronized with `DaemonitorMcpServer.kt`.
- Screenshot assets in `website/content/assets/screenshots/` match `docs/images/`.
- Legacy redirect targets (`cli.html` and `javascripts/legacy-redirects.js`) resolve to valid pages.

## Preparing a release

Write public notes in `docs/release/X.Y.Z-notes.md`. Start with `# Daemonitor X.Y.Z`, a blank line and a one-paragraph summary. Use absolute links. The summary appears on the homepage. The changelog includes the complete notes from 1.5.0 onward. Keep private preparation notes outside these files.

Run these commands from the repository root to refresh the release pages and synthetic desktop screenshots. Commit the generated changes, including `desktop-version.txt`.

```bash
python3 website/scripts/sync_release.py
./gradlew captureReadmeScreenshots
cp docs/images/{live-monitor,process-visual,build-history,host-context,process-io,xcode-session}.png website/content/assets/screenshots/desktop/
```

When the terminal display changes, regenerate its synthetic capture too.

```bash
(cd cored && go run -tags docscreenshot ./cmd/docscreenshot) | uv run --with pillow python scripts/ansi_to_png.py docs/images/cli-monitor.png
cp docs/images/cli-monitor.png website/content/assets/screenshots/tui/
```

CI generates both pages before building. Release publication requires a successful build from the tag, matching versions, current desktop captures and screenshot parity. Pages waits until the version on main matches the latest stable GitHub release. The documentation workflow runs again when the release workflow completes.
