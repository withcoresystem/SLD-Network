#!/usr/bin/env bash
# Install the SLD-Network Cockpit module system-wide.
# Usage: sudo ./deploy/install-cockpit-module.sh
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
SRC="$ROOT/deploy/cockpit/sld-network"
DEST="/usr/share/cockpit/sld-network"

if [[ ${EUID} -ne 0 ]]; then
  echo "must run as root" >&2
  exit 1
fi

if [[ ! -f "$SRC/manifest.json" ]]; then
  echo "module source not found: $SRC" >&2
  exit 1
fi

install -d -m 0755 "$DEST"
install -m 0644 "$SRC/manifest.json" "$SRC/index.html" "$SRC/app.js" "$SRC/app.css" "$DEST/"

install -d -m 0755 /etc/sld-network
if [[ ! -f /etc/sld-network/cockpit-checks.json ]]; then
  install -m 0644 "$SRC/checks.example.json" /etc/sld-network/cockpit-checks.json
  echo "installed default /etc/sld-network/cockpit-checks.json"
else
  echo "kept existing /etc/sld-network/cockpit-checks.json"
fi

echo "installed $DEST"
echo "Cockpit package list:"
cockpit-bridge --packages | grep -E '^sld-network\s' || true
