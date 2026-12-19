#!/usr/bin/env bash
# Run from the repository root after validating the current documentation.
set -euo pipefail
latest=${1:?expected a stable release tag}
[[ "$latest" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 1
version_file=docs/images/desktop-version.txt
if [[ "$latest" == "v$(cat "$version_file")" ]]; then
  echo "Publishing current documentation for $latest"
  exit 0
fi

# Release documentation can land after the tag. Find the last matching
# snapshot on main, keeping its navigation, release notes and screenshots.
snapshot=
while read -r commit; do
  version=$(git show "$commit:$version_file" 2>/dev/null || true)
  if [[ "v$version" == "$latest" ]]; then
    snapshot=$commit
    break
  fi
done < <(git log --first-parent --format=%H -- website "$version_file")
if [[ -z "$snapshot" ]]; then
  echo "No documentation snapshot for $latest" >&2
  exit 1
fi

echo "Building $latest from $snapshot with current Store pages"
stage=$(mktemp -d)
git archive "$snapshot" website/content website/zensical.toml | tar -x -C "$stage"
cp website/content/reference/mac-app-store-{privacy,support}.md "$stage/website/content/reference/"
python3 - "$stage/website/zensical.toml" <<'PY'
from pathlib import Path
import sys

config = Path(sys.argv[1])
text = config.read_text()
anchor = '        { "Storage, retention, and privacy"'
for page, title in [('privacy', 'privacy policy'), ('support', 'support')]:
    path = f'reference/mac-app-store-{page}.md'
    if path not in text:
        pos = text.index(anchor)
        text = text[:pos] + f'        {{ "Mac App Store {title}" = "{path}" }},\n' + text[pos:]
config.write_text(text)
PY
uv run --locked --project "$PWD/website" --directory "$stage/website" zensical build --clean
for page in privacy support; do
  test -s "$stage/website/build/reference/mac-app-store-$page/index.html"
done
mv website/build "$stage/current-build"
mv "$stage/website/build" website/build
