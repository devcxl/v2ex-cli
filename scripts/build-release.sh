#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
RAW_VERSION="${1:-}"
OUT_DIR="${2:-$ROOT/dist}"

if [[ -z "$RAW_VERSION" ]]; then
  echo "usage: $0 <version> [output-dir]" >&2
  echo "example: $0 v0.1.0" >&2
  exit 2
fi

VERSION="${RAW_VERSION#v}"
if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+([+-][0-9A-Za-z.-]+)?$ ]]; then
  echo "error: invalid version '$RAW_VERSION' (expected semver such as 0.1.0 or v0.1.0-rc.1)" >&2
  exit 2
fi

for tool in go tar zip sha256sum; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "error: required tool not found: $tool" >&2
    exit 1
  fi
done

cd "$ROOT"
mkdir -p -- "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd -P)"
if [[ "$OUT_DIR" == "/" || "$OUT_DIR" == "$ROOT" ]]; then
  echo "error: refusing to use '$OUT_DIR' as the output directory" >&2
  exit 2
fi
rm -rf -- "$OUT_DIR"
mkdir -p -- "$OUT_DIR"

STAGE="$OUT_DIR/.stage"
trap 'rm -rf -- "$STAGE"' EXIT
mkdir -p -- "$STAGE"

TARGETS=(
  "linux amd64"
  "linux arm64"
  "darwin amd64"
  "darwin arm64"
  "windows amd64"
  "windows arm64"
)

for target in "${TARGETS[@]}"; do
  read -r goos goarch <<<"$target"
  binary="v2ex"
  ext="tar.gz"
  if [[ "$goos" == "windows" ]]; then
    binary="v2ex.exe"
    ext="zip"
  fi

  target_dir="$STAGE/${goos}_${goarch}"
  mkdir -p -- "$target_dir"
  echo "building ${goos}/${goarch}"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build \
    -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o "$target_dir/$binary" \
    ./cmd/v2ex
  cp README.md "$target_dir/README.md"

  archive="v2ex_${VERSION}_${goos}_${goarch}.${ext}"
  if [[ "$goos" == "windows" ]]; then
    (cd "$target_dir" && zip -q -X "$OUT_DIR/$archive" "$binary" README.md)
  else
    tar -czf "$OUT_DIR/$archive" -C "$target_dir" "$binary" README.md
  fi
done

rm -rf -- "$STAGE"
(
  cd "$OUT_DIR"
  LC_ALL=C sha256sum v2ex_*.tar.gz v2ex_*.zip >checksums.txt
)

echo "Artifacts in $OUT_DIR:"
cat "$OUT_DIR/checksums.txt"
