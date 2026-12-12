#!/usr/bin/env bash
# Build the server release bundle used by setup.sh.
#
# Bundle layout:
#   sld-network-<version>-linux-amd64/
#     bin/sld-network
#     bin/sld-backup-mount
#     deploy/...
#     setup.sh
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
VERSION=${VERSION:-1.0.0}
OUTDIR=${OUTDIR:-"$ROOT/dist"}
NAME="sld-network-${VERSION}-linux-amd64"
PDF=${PDF:-"$ROOT/dist/SLD-Network-Administration-Guide-${VERSION}.pdf"}

if [[ ! -f "$PDF" ]]; then
  if [[ "${ALLOW_MISSING_DOCS:-0}" == "1" ]]; then
    echo "WARNING: documentation PDF missing: $PDF" >&2
  else
    echo "ERROR: documentation PDF missing: $PDF" >&2
    echo "Place the guide PDF in dist/ or set PDF=/path/to/file.pdf" >&2
    exit 1
  fi
fi

cd "$ROOT"
go build -trimpath -o bin/sld-network ./cmd/sld-network
go build -trimpath -o bin/sld-backup-mount ./cmd/sld-backup-mount

STAGE=$(mktemp -d)
trap 'rm -rf "$STAGE"' EXIT
DEST="$STAGE/$NAME"
install -d "$DEST/bin" "$DEST/deploy" "$DEST/docs"
install -m 0755 bin/sld-network "$DEST/bin/sld-network"
install -m 0755 bin/sld-backup-mount "$DEST/bin/sld-backup-mount"
cp -a deploy/. "$DEST/deploy/"
install -m 0755 setup.sh "$DEST/setup.sh"
if [[ -f "$PDF" ]]; then
  install -m 0644 "$PDF" "$DEST/docs/"
fi
printf '%s\n' "$VERSION" > "$DEST/VERSION"

mkdir -p "$OUTDIR"
tar -C "$STAGE" -czf "$OUTDIR/$NAME.tar.gz" "$NAME"
ls -lh "$OUTDIR/$NAME.tar.gz"
