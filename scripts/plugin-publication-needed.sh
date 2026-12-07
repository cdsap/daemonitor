#!/usr/bin/env bash
# Read-only publication gate for automatic native releases.
set -euo pipefail

version="${1:-}"
if [[ ! "$version" =~ ^[0-9A-Za-z][0-9A-Za-z._-]*$ ]]; then
  echo "Invalid Gradle plugin version" >&2
  exit 1
fi

marker="https://plugins.gradle.org/m2/io/github/cdsap/daemonitor/io.github.cdsap.daemonitor.gradle.plugin/$version/io.github.cdsap.daemonitor.gradle.plugin-$version.pom"
status="$(curl --silent --show-error --location --max-time 30 --retry 2 \
  --output /dev/null --write-out '%{http_code}' "$marker")"
case "$status" in
  200) echo "publish=false" ;;
  404) echo "publish=true" ;;
  *) echo "Could not verify plugin publication (HTTP $status)" >&2; exit 1 ;;
esac
