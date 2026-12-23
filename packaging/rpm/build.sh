#!/usr/bin/env bash
# Build the Linux RPM for RHEL/Alma/Rocky 9/10 x86_64.
#
# Run on a RHEL-family build host with rpm-build installed:
#   sudo dnf install -y rpm-build
#   ./packaging/rpm/build.sh
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
VERSION=${VERSION:-1.1.0}
OUTDIR=${OUTDIR:-"$ROOT/dist"}
AGENT_BIN=${AGENT_BIN:-"$ROOT/bin/sld-agent"}

if ! command -v rpmbuild >/dev/null 2>&1; then
  echo "rpmbuild not found; install rpm-build on RHEL/Alma/Rocky" >&2
  exit 1
fi
if [[ ! -f "$AGENT_BIN" ]]; then
  echo "missing Linux agent binary: $AGENT_BIN" >&2
  echo "build it with: make agent" >&2
  exit 1
fi

TOP=$(mktemp -d)
trap 'rm -rf "$TOP"' EXIT
mkdir -p "$TOP"/{BUILD,BUILDROOT,RPMS,SOURCES,SPECS,SRPMS}
install -m 0755 "$AGENT_BIN" "$TOP/SOURCES/sld-agent"
install -m 0644 "$ROOT/deploy/sld-agent.service" "$TOP/SOURCES/sld-agent.service"
install -m 0644 "$ROOT/deploy/agent-config.example.json" "$TOP/SOURCES/agent-config.example.json"
cp "$ROOT/packaging/rpm/sld-agent.spec" "$TOP/SPECS/sld-agent.spec"

rpmbuild -bb --define "_topdir $TOP" "$TOP/SPECS/sld-agent.spec"

mkdir -p "$OUTDIR"
cp "$TOP"/RPMS/x86_64/*.rpm "$OUTDIR/"
ls -lh "$OUTDIR"/sld-agent-"$VERSION"-*.rpm
