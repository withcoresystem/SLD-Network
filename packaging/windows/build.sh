#!/usr/bin/env bash
# Build the Windows NSIS setup from the prebuilt sld-agent.exe.
#
# Usage:
#   VERSION=1.1.0 ./packaging/windows/build.sh
#
# Requires makensis (NSIS). The resulting setup is unsigned; verify the
# published SHA256SUMS until Authenticode signing is available.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
VERSION=${VERSION:-1.1.0}
OUTDIR=${OUTDIR:-"$ROOT/dist"}
AGENT_EXE=${AGENT_EXE:-"$ROOT/bin/sld-agent.exe"}
INSTALL_PS1=${INSTALL_PS1:-"$ROOT/deploy/install-agent-windows.ps1"}
MAKENSIS=${MAKENSIS:-makensis}

if [[ ! -f "$AGENT_EXE" ]]; then
  echo "missing Windows agent binary: $AGENT_EXE" >&2
  echo "build it with: make agent-windows" >&2
  exit 1
fi
if [[ ! -f "$INSTALL_PS1" ]]; then
  echo "missing installer script: $INSTALL_PS1" >&2
  exit 1
fi
if ! command -v "$MAKENSIS" >/dev/null 2>&1; then
  echo "makensis not found; install NSIS (mingw-nsis-base + mingw32-nsis or nsis)" >&2
  exit 1
fi

mkdir -p "$OUTDIR"
"$MAKENSIS" -V2 \
  -DVERSION="$VERSION" \
  -DOUTDIR="$OUTDIR" \
  -DAGENT_EXE="$AGENT_EXE" \
  -DINSTALL_PS1="$INSTALL_PS1" \
  "$ROOT/packaging/windows/sld-agent.nsi"

ls -lh "$OUTDIR/sld-agent-$VERSION-windows-amd64-setup.exe"
