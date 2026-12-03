#!/usr/bin/env bash
# Cross-compile daemonitor-cored for common release targets (CGO_ENABLED=0).
# Usage: cross-compile-cored.sh [output-dir]
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
GO_CORE="$(cd "$SCRIPT_DIR/.." && pwd)"
OUT="${1:-$GO_CORE/bin/cross}"
# Resolve relative paths against the caller's cwd before we cd into the module.
if [[ "$OUT" != /* ]]; then
  OUT="$(pwd)/$OUT"
fi
mkdir -p "$OUT"

# goos/goarch/filename
targets=(
  "darwin/arm64/daemonitor-cored-darwin-arm64"
  "darwin/amd64/daemonitor-cored-darwin-amd64"
  "linux/amd64/daemonitor-cored-linux-amd64"
  "linux/arm64/daemonitor-cored-linux-arm64"
  "windows/amd64/daemonitor-cored-windows-amd64.exe"
  "windows/arm64/daemonitor-cored-windows-arm64.exe"
)

echo "==> Cross-compiling daemonitor-cored into $OUT"
cd "$GO_CORE"
ldflags="-s -w"
if [[ -n "${DAEMONITOR_VERSION:-}" ]]; then
  ldflags+=" -X github.com/cdsap/daemonitor/cored/internal/buildinfo.Version=${DAEMONITOR_VERSION}"
fi
for spec in "${targets[@]}"; do
  IFS=/ read -r goos goarch name <<<"$spec"
  echo "  - $goos/$goarch → $name"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags="$ldflags" \
    -o "$OUT/$name" ./cmd/daemonitor-cored
done

echo "==> Done"
ls -la "$OUT"
