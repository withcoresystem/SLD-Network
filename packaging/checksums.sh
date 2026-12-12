#!/usr/bin/env bash
# Generate SHA256SUMS for release artifacts in dist/.
set -euo pipefail
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
DIST=${DIST:-"$ROOT/dist"}
cd "$DIST"

files=(sld-agent-* sld-network-*)
if compgen -G "SLD-Network-Administration-Guide-*.pdf" >/dev/null; then
  files+=(SLD-Network-Administration-Guide-*.pdf)
else
  echo "WARNING: administration guide PDF is missing from $DIST" >&2
fi

sha256sum "${files[@]}" > SHA256SUMS
cat SHA256SUMS
