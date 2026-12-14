"""Generate public release highlights from the same notes used by release.yml."""
import argparse
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SITE = ROOT / "website/content"
BEGIN = "<!-- release:start -->"
END = "<!-- release:end -->"


def version_of(root):
    build = (root / "build.gradle.kts").read_text(encoding="utf-8")
    match = re.search(r'^val nativePackageVersion = "(\d+\.\d+\.\d+)"$', build, re.M)
    if not match or f'version = "{match[1]}"' not in build.splitlines():
        raise ValueError("Gradle version and nativePackageVersion must match")
    return match[1]


def key(version):
    return tuple(map(int, version.split(".")))


def sections(root, tag=None):
    version = version_of(root)
    if tag is not None and tag != f"v{version}":
        raise ValueError(f"Release tag {tag} does not match v{version}")
    # Older releases use internal preparation notes. Keep their public summaries curated.
    notes = root / "docs/release"
    versions = {version}
    for path in notes.glob("*-notes.md"):
        match = re.fullmatch(r"(\d+\.\d+\.\d+)-notes.md", path.name)
        if match and (1, 5, 0) <= key(match[1]) < key(version):
            versions.add(match[1])
    entries = []
    for v in sorted(versions, key=key, reverse=True):
        path = notes / f"{v}-notes.md"
        title, _, body = path.read_text(encoding="utf-8").strip().partition("\n\n")
        summary = body.split("\n\n", 1)[0].strip()
        if title != f"# Daemonitor {v}" or not summary or summary.startswith("#"):
            raise ValueError(f"{path.name} needs a matching title and public summary")
        url = f"https://github.com/cdsap/daemonitor/releases/tag/v{v}"
        if v == version:
            home = f"## What’s new in {v}\n\n{summary}\n\n[Release highlights](changelog/index.md)"
        entries.append(f"## [v{v}]({url})\n\n" + re.sub(r"^(##+ )", r"#\1", body, flags=re.M))
    return {"index.md": home, "changelog/index.md": "\n\n".join(entries)}


def update(text, block):
    if text.count(BEGIN) != 1 or text.count(END) != 1 or text.index(BEGIN) > text.index(END):
        raise ValueError("Expected one ordered pair of release markers")
    return text.partition(BEGIN)[0] + BEGIN + "\n\n" + block + "\n\n" + END + text.partition(END)[2]


def sync(check, tag=None):
    stale = []
    for name, block in sections(ROOT, tag).items():
        path = SITE / name
        old = path.read_text(encoding="utf-8")
        new = update(old, block)
        if new != old:
            if check:
                stale.append(name)
            else:
                path.write_text(new, encoding="utf-8")
    if stale:
        raise ValueError(f"Stale {', '.join(stale)}. Run python3 website/scripts/sync_release.py")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--tag")
    args = parser.parse_args()
    try:
        sync(args.check, args.tag)
    except (OSError, ValueError) as error:
        parser.error(str(error))
