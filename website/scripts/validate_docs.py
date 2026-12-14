#!/usr/bin/env python3
"""Validate Daemonitor Zensical documentation structure, links, assets, and code sync."""

from __future__ import annotations

import argparse
import hashlib
import re
import sys
import sync_release
import tomllib
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]
WEBSITE_DIR = REPO_ROOT / "website"
CONTENT_DIR = WEBSITE_DIR / "content"
BUILD_DIR = WEBSITE_DIR / "build"
CONFIG_PATH = WEBSITE_DIR / "zensical.toml"

FORBIDDEN_TRACKERS = (
    "google-analytics.com",
    "googletagmanager.com",
    "plausible.io",
    "segment.com",
    "mixpanel.com",
)

HARDCODED_INSTALLER_RE = re.compile(r"Daemonitor-\d+\.\d+\.\d+")
MD_LINK_RE = re.compile(r"(!?)\[([^\]]*)\]\(([^)]+)\)")


def extract_nav_paths(nav_obj: object) -> list[str]:
    paths: list[str] = []
    if isinstance(nav_obj, str):
        paths.append(nav_obj)
    elif isinstance(nav_obj, list):
        for item in nav_obj:
            paths.extend(extract_nav_paths(item))
    elif isinstance(nav_obj, dict):
        for value in nav_obj.values():
            paths.extend(extract_nav_paths(value))
    return paths


def sha256_file(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def strip_code_blocks(text: str) -> str:
    return re.sub(r"```[\s\S]*?```", "", text)


def validate_nav_and_links(errors: list[str]) -> None:
    config = tomllib.loads(CONFIG_PATH.read_text(encoding="utf-8"))
    nav_paths = extract_nav_paths(config.get("project", {}).get("nav", []))
    if not nav_paths:
        errors.append("zensical.toml defines an empty project.nav")
        return

    nav_set = set(nav_paths)
    for rel in nav_paths:
        target = CONTENT_DIR / rel
        if not target.is_file():
            errors.append(f"nav entry missing file: website/content/{rel}")

    md_files = sorted(CONTENT_DIR.rglob("*.md"))
    for md_file in md_files:
        rel = md_file.relative_to(CONTENT_DIR).as_posix()
        if rel not in nav_set:
            errors.append(f"markdown file not listed in zensical.toml nav: {rel}")

        raw_text = md_file.read_text(encoding="utf-8")
        for tracker in FORBIDDEN_TRACKERS:
            if tracker in raw_text:
                errors.append(f"forbidden tracker '{tracker}' found in {rel}")
        if HARDCODED_INSTALLER_RE.search(raw_text):
            errors.append(f"hardcoded installer version found in {rel}")

        body = strip_code_blocks(raw_text)
        for is_img, alt, dest in MD_LINK_RE.findall(body):
            if is_img == "!" and not alt.strip():
                errors.append(f"image missing alt text in {rel}: {dest}")
            dest_clean = dest.strip().split()[0]
            if (
                dest_clean.startswith(("http://", "https://", "mailto:", "#"))
                or not dest_clean
            ):
                continue
            path_part = dest_clean.split("#", 1)[0]
            if not path_part:
                continue
            resolved = (md_file.parent / path_part).resolve()
            if not resolved.exists():
                errors.append(f"broken relative link in {rel}: {dest_clean}")


def validate_screenshot_parity(errors: list[str]) -> None:
    pairs = [
        (
            REPO_ROOT / "docs/images/live-monitor.png",
            CONTENT_DIR / "assets/screenshots/desktop/live-monitor.png",
        ),
        (
            REPO_ROOT / "docs/images/process-visual.png",
            CONTENT_DIR / "assets/screenshots/desktop/process-visual.png",
        ),
        (
            REPO_ROOT / "docs/images/build-history.png",
            CONTENT_DIR / "assets/screenshots/desktop/build-history.png",
        ),
        (
            REPO_ROOT / "docs/images/cli-monitor.png",
            CONTENT_DIR / "assets/screenshots/tui/cli-monitor.png",
        ),
    ]
    pairs.extend(
        (REPO_ROOT / "docs/images" / name, CONTENT_DIR / "assets/screenshots/desktop" / name)
        for name in ("host-context.png", "process-io.png", "xcode-session.png")
    )
    for src, dst in pairs:
        if not src.is_file():
            errors.append(f"missing source screenshot: {src.relative_to(REPO_ROOT)}")
            continue
        if not dst.is_file():
            errors.append(f"missing website screenshot: {dst.relative_to(REPO_ROOT)}")
            continue
        if sha256_file(src) != sha256_file(dst):
            errors.append(
                f"screenshot out of sync: {dst.relative_to(REPO_ROOT)} != {src.relative_to(REPO_ROOT)}"
            )


def validate_implementation_sync(errors: list[str]) -> None:
    # 1. CLI commands & flags vs cored/internal/command/command.go
    cmd_go = (REPO_ROOT / "cored/internal/command/command.go").read_text(encoding="utf-8")
    cli_doc = (CONTENT_DIR / "reference/cli-commands.md").read_text(encoding="utf-8")

    expected_commands = re.findall(r'case\s+"([a-z]+)":', cmd_go)
    format_cases = {"plain", "json", "jsonl", "csv", "gradle", "bazel", "xcode"}
    for cmd in sorted(set(expected_commands) - format_cases):
        if f"`daemonitor-cli {cmd}" not in cli_doc:
            errors.append(
                f"CLI command '{cmd}' from command.go not documented in reference/cli-commands.md"
            )

    expected_flags = re.findall(r'--([a-z][a-z0-9-]+)', cmd_go)
    for flag in sorted(set(expected_flags)):
        if flag in ("version", "help"):
            continue
        if f"`--{flag}" not in cli_doc:
            errors.append(
                f"CLI flag '--{flag}' from command.go not documented in reference/cli-commands.md"
            )

    # 2. ProcessType enum vs reference/process-types.md
    gradle_proc_kt = (
        REPO_ROOT
        / "core/src/main/kotlin/io/github/cdsap/daemonitor/domain/model/GradleProcess.kt"
    ).read_text(encoding="utf-8")
    enum_match = re.search(r"enum class ProcessType\s*\{([\s\S]*?)\}", gradle_proc_kt)
    if not enum_match:
        errors.append("could not parse ProcessType enum in GradleProcess.kt")
    else:
        proc_doc = (CONTENT_DIR / "reference/process-types.md").read_text(encoding="utf-8")
        enum_body = enum_match.group(1).split(";", 1)[0]
        enum_body_no_comments = re.sub(r"//.*", "", enum_body)
        for ident in re.findall(r"(?m)^\s*([A-Z][A-Z0-9_]+)\b", enum_body_no_comments):
            if f"`{ident}`" not in proc_doc:
                errors.append(
                    f"ProcessType '{ident}' missing from reference/process-types.md"
                )

    # 3. MCP tools vs integrations/mcp.md
    mcp_kt = (
        REPO_ROOT
        / "src/main/kotlin/io/github/cdsap/daemonitor/mcp/DaemonitorMcpServer.kt"
    ).read_text(encoding="utf-8")
    mcp_doc = (CONTENT_DIR / "integrations/mcp.md").read_text(encoding="utf-8")
    for tool_name in sorted(set(re.findall(r'"(daemonitor_[a-z0-9_]+)"', mcp_kt))):
        if f"`{tool_name}`" not in mcp_doc:
            errors.append(
                f"MCP tool '{tool_name}' from DaemonitorMcpServer.kt missing from integrations/mcp.md"
            )


def validate_legacy_redirects(errors: list[str]) -> None:
    cli_html = CONTENT_DIR / "cli.html"
    if not cli_html.is_file():
        errors.append("missing legacy compatibility page: website/content/cli.html")
    elif "reference/cli-commands/" not in cli_html.read_text(encoding="utf-8"):
        errors.append("website/content/cli.html does not redirect to reference/cli-commands/")

    js_path = CONTENT_DIR / "javascripts/legacy-redirects.js"
    if not js_path.is_file():
        errors.append("missing website/content/javascripts/legacy-redirects.js")
        return

    js_text = js_path.read_text(encoding="utf-8")
    for frag, target in re.findall(r'"(#[a-z-]+)":\s*"([^"]+)"', js_text):
        norm = target.rstrip("/")
        if not (
            (CONTENT_DIR / f"{norm}.md").is_file()
            or (CONTENT_DIR / norm / "index.md").is_file()
        ):
            errors.append(
                f"legacy redirect {frag} -> {target} does not map to a markdown page"
            )


def validate_build_output(errors: list[str]) -> None:
    if not BUILD_DIR.is_dir():
        errors.append("website/build/ does not exist; run zensical build first")
        return

    for required in ("index.html", "cli.html", "sitemap.xml", "search.json"):
        if not (BUILD_DIR / required).is_file():
            errors.append(f"expected generated build artifact missing: build/{required}")

    version = sync_release.version_of(REPO_ROOT)
    for page, marker in (("index.html", f"What’s new in {version}"),
                         ("changelog/index.html", f"/releases/tag/v{version}")):
        path = BUILD_DIR / page
        if not path.is_file() or marker not in path.read_text(encoding="utf-8"):
            errors.append(f"build/{page} missing current release {version}")

    search_path = BUILD_DIR / "search.json"
    if search_path.is_file():
        search_text = search_path.read_text(encoding="utf-8").lower()
        for query in (
            "gradle daemon",
            "kotlin daemon",
            "bazel kotlin worker",
            "xcode compiler",
            "kotlin toolchain",
            "amper",
            "rss",
            "cpu",
            "jvm heap",
            "garbage collection",
            "metaspace",
            "process hierarchy",
            "build history",
            "observation sessions",
            "bep",
            "develocity",
            "mcp",
        ):
            if query not in search_text:
                errors.append(f"representative search term '{query}' not found in build/search.json")
        if "docs/plans/" in search_text and "do not publish" not in search_text:
            errors.append("internal docs/plans/ appears unexpectedly in build/search.json")


def main() -> int:
    parser = argparse.ArgumentParser(description="Validate Daemonitor documentation site.")
    parser.add_argument(
        "--check-build",
        action="store_true",
        help="Also validate generated HTML, sitemap, and search index under website/build/.",
    )
    args = parser.parse_args()

    errors: list[str] = []
    try:
        sync_release.sync(check=True)
        marker = REPO_ROOT / "docs/images/desktop-version.txt"
        if marker.read_text().strip() != sync_release.version_of(REPO_ROOT):
            errors.append("Stale desktop captures. Run ./gradlew captureReadmeScreenshots")
    except (OSError, ValueError) as error:
        errors.append(str(error))
    validate_nav_and_links(errors)
    validate_screenshot_parity(errors)
    validate_implementation_sync(errors)
    validate_legacy_redirects(errors)
    if args.check_build:
        validate_build_output(errors)

    if errors:
        print("Documentation validation failed:", file=sys.stderr)
        for err in errors:
            print(f"  - {err}", file=sys.stderr)
        return 1

    print("Documentation validation passed.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
