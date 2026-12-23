#!/usr/bin/env bash
# SLD-Network server installer
# Simple Label Designer - Network Edition
# CORESYSTEM VN <support@coresystem.vn>
#
# Tested on AlmaLinux 9.9/10.3 and RHEL 10.3 x86_64.
#
# Default release source:
#   https://github.com/withcoresystem/SLD-Network/releases/download/v<version>
# Override SLD_REPO / SLD_RELEASE_BASE_URL when publishing from the desktop
# branch instead of a separate repository.
set -euo pipefail

SLD_VERSION=${SLD_VERSION:-1.1.0}
REPO=${SLD_REPO:-withcoresystem/SLD-Network}
RELEASE_BASE=${SLD_RELEASE_BASE_URL:-}
SERVER_BUNDLE=${SLD_SERVER_BUNDLE:-}
SERVER_BUNDLE_URL=${SLD_SERVER_BUNDLE_URL:-}
RESTIC_VERSION=${SLD_RESTIC_VERSION:-0.20.0}
RESTIC_BASE=${SLD_RESTIC_BASE_URL:-https://github.com/restic/restic/releases/download/v${RESTIC_VERSION}}
RESTIC_FILE="restic_${RESTIC_VERSION}_linux_amd64.bz2"
RESTIC_DEST=/usr/libexec/sld-network/restic
SITE_ADDRESS=${SLD_SITE_ADDRESS:-}
MIN_FREE_MB=${SLD_MIN_FREE_MB:-5120}
SKIP_INTERNET_CHECK=${SLD_SKIP_INTERNET_CHECK:-0}

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
WORK_DIR=""
BUNDLE_TMP=""

log()  { printf '\n== %s\n' "$*"; }
warn() { printf 'WARNING: %s\n' "$*" >&2; }
die()  { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
cleanup() {
  if [[ -n "$WORK_DIR" ]]; then rm -rf "$WORK_DIR"; fi
  if [[ -n "$BUNDLE_TMP" ]]; then rm -f "$BUNDLE_TMP"; fi
}
trap cleanup EXIT

usage() {
  cat <<EOF
Usage: sudo ./setup.sh [options]

Options:
  --site-address URL   Public HTTPS URL, e.g. https://sld.example.local
  --version VERSION    SLD-Network version (default: ${SLD_VERSION})
  --repo OWNER/REPO    GitHub repository (default: ${REPO})
  --bundle FILE        Use a local server bundle instead of downloading
  --help               Show this help

Environment overrides:
  SLD_SITE_ADDRESS, SLD_VERSION, SLD_REPO, SLD_RELEASE_BASE_URL,
  SLD_SERVER_BUNDLE, SLD_SERVER_BUNDLE_URL, SLD_RESTIC_VERSION,
  SLD_RESTIC_BASE_URL, SLD_MIN_FREE_MB, SLD_SKIP_INTERNET_CHECK=1
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --site-address) SITE_ADDRESS=${2:-}; shift 2 ;;
    --version) SLD_VERSION=${2:-}; shift 2 ;;
    --repo) REPO=${2:-}; shift 2 ;;
    --bundle) SERVER_BUNDLE=${2:-}; shift 2 ;;
    --help|-h) usage; exit 0 ;;
    *) die "unknown option: $1" ;;
  esac
done

SITE_ADDRESS=${SITE_ADDRESS%/}
if [[ -z "$RELEASE_BASE" ]]; then
  RELEASE_BASE="https://github.com/${REPO}/releases/download/v${SLD_VERSION}"
fi
if [[ -z "$SERVER_BUNDLE_URL" ]]; then
  SERVER_BUNDLE_URL="${RELEASE_BASE}/sld-network-${SLD_VERSION}-linux-amd64.tar.gz"
fi

[[ ${EUID} -eq 0 ]] || die "run as root: sudo ./setup.sh --site-address https://sld.example.local"
if [[ -e /run/ostree-booted ]]; then
  die "immutable bootc/ostree host detected; use the bootc image packaging (packaging/bootc) instead of setup.sh"
fi
[[ $SLD_VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9._-]+)?$ ]] || die "invalid version: ${SLD_VERSION}"

if [[ -z "$SITE_ADDRESS" ]]; then
  HOST_FQDN=$(hostname -f 2>/dev/null || true)
  if [[ -n "$HOST_FQDN" && "$HOST_FQDN" != "localhost" ]]; then
    SITE_ADDRESS="https://${HOST_FQDN}"
  else
    die "site address is required: --site-address https://sld.example.local"
  fi
fi
[[ "$SITE_ADDRESS" == https://* ]] || die "site address must start with https://"

source /etc/os-release
case "${ID:-}:${ID_LIKE:-}" in
  almalinux:*|rhel:*|rocky:*|centos:*|*:rhel*|*:fedora*) ;;
  *) die "RHEL-family 9/10 is required (found ${PRETTY_NAME:-unknown})" ;;
esac
MAJOR_VERSION=${VERSION_ID%%.*}
[[ "$MAJOR_VERSION" == "9" || "$MAJOR_VERSION" == "10" ]] || die "RHEL/Alma/Rocky 9 or 10 required"
[[ "$(uname -m)" == "x86_64" ]] || die "x86_64 is required"

command -v systemctl >/dev/null || die "systemd is required"
command -v dnf >/dev/null || die "dnf is required"

if [[ "$SKIP_INTERNET_CHECK" != "1" ]]; then
  log "Checking Internet access"
  curl -fsSI --max-time 10 https://github.com >/dev/null || die "Internet access to GitHub is required"
  curl -fsSI --max-time 10 https://copr.fedorainfracloud.org >/dev/null || die "Internet access to COPR is required"
fi

FREE_MB=$(df -Pm /var 2>/dev/null | awk 'NR==2 {print $4}' || true)
if [[ -n "$FREE_MB" && "$FREE_MB" =~ ^[0-9]+$ && "$FREE_MB" -lt "$MIN_FREE_MB" ]]; then
  warn "/var has only ${FREE_MB} MB free (recommended >= ${MIN_FREE_MB} MB). Installation will continue."
fi
SELINUX_MODE=$(getenforce 2>/dev/null || echo Disabled)
[[ "$SELINUX_MODE" == "Disabled" ]] && warn "SELinux is disabled; production hardening is weaker."

log "Installing base packages"
dnf install -y dnf-plugins-core curl tar bzip2 cockpit firewalld \
  policycoreutils-python-utils selinux-policy-devel checkpolicy

log "Preparing SLD-Network service account and directories"
getent group sld-network >/dev/null || groupadd -r sld-network
getent passwd sld-network >/dev/null || useradd -r -g sld-network \
  -d /var/lib/sld-network -s /sbin/nologin -c "SLD-Network service" sld-network
install -d -m 0700 -o sld-network -g sld-network /var/lib/sld-network
install -d -m 0750 -o sld-network -g sld-network /var/log/sld-network
install -d -m 0750 -o root -g sld-network /etc/sld-network

log "Locating server bundle ${SLD_VERSION}"
if [[ -n "$SERVER_BUNDLE" ]]; then
  [[ -e "$SERVER_BUNDLE" ]] || die "server bundle not found: $SERVER_BUNDLE"
  if [[ -d "$SERVER_BUNDLE" ]]; then
    SRC="$SERVER_BUNDLE"
  else
    WORK_DIR=$(mktemp -d)
    tar -xzf "$SERVER_BUNDLE" -C "$WORK_DIR"
    SRC=$(find "$WORK_DIR" -mindepth 1 -maxdepth 1 -type d -name 'sld-network-*' | head -1)
    [[ -n "$SRC" ]] || die "bundle does not contain sld-network-* directory"
  fi
elif [[ -x "$SCRIPT_DIR/bin/sld-network" && -d "$SCRIPT_DIR/deploy" ]]; then
  SRC="$SCRIPT_DIR"
else
  BUNDLE_TMP=$(mktemp /tmp/sld-network-bundle.XXXXXX.tar.gz)
  log "Downloading server bundle"
  curl -fL --retry 3 --connect-timeout 15 "$SERVER_BUNDLE_URL" -o "$BUNDLE_TMP"
  if CHECKSUMS=$(mktemp) && curl -fsSL --max-time 20 "${RELEASE_BASE}/SHA256SUMS" -o "$CHECKSUMS" 2>/dev/null; then
    (cd "$(dirname "$BUNDLE_TMP")" && grep " $(basename "$BUNDLE_TMP")$" "$CHECKSUMS" | sha256sum -c -) \
      || { rm -f "$CHECKSUMS"; die "server bundle SHA256 verification failed"; }
    rm -f "$CHECKSUMS"
  else
    warn "SHA256SUMS not available for server bundle; continuing"
  fi
  WORK_DIR=$(mktemp -d)
  tar -xzf "$BUNDLE_TMP" -C "$WORK_DIR"
  SRC=$(find "$WORK_DIR" -mindepth 1 -maxdepth 1 -type d -name 'sld-network-*' | head -1)
  [[ -n "$SRC" ]] || die "server bundle layout is invalid"
fi
[[ -x "$SRC/bin/sld-network" ]] || die "server binary missing from bundle"
[[ -f "$SRC/deploy/sld-network.service" ]] || die "systemd unit missing from bundle"

log "Installing SLD-Network files"
install -m 0755 "$SRC/bin/sld-network" /usr/local/bin/sld-network
install -d -m 0755 /usr/libexec/sld-network
install -m 0755 "$SRC/bin/sld-backup-mount" /usr/libexec/sld-network/sld-backup-mount
install -m 0644 "$SRC/deploy/sld-network.service" /etc/systemd/system/sld-network.service
install -m 0644 "$SRC/deploy/sld-backup-mount.service" /etc/systemd/system/sld-backup-mount.service
install -m 0644 "$SRC/deploy/sld-backup-mount.path" /etc/systemd/system/sld-backup-mount.path

DOC_PDF=""
if [[ -d "$SRC/docs" ]]; then
  DOC_PDF=$(find "$SRC/docs" -maxdepth 1 -type f -name 'SLD-Network-Administration-Guide-*.pdf' 2>/dev/null | head -1 || true)
fi
if [[ -n "$DOC_PDF" ]]; then
  install -d -m 0755 /usr/share/doc/sld-network
  install -m 0644 "$DOC_PDF" /usr/share/doc/sld-network/
fi

if [[ "$SELINUX_MODE" != "Disabled" ]]; then
  log "Installing SELinux policy"
  (
    cd "$SRC/deploy/selinux"
    make -f /usr/share/selinux/devel/Makefile sld_network.pp >/dev/null
    semodule -i sld_network.pp
    make -f /usr/share/selinux/devel/Makefile sld_network_backup.pp >/dev/null
    semodule -i sld_network_backup.pp
  )
  semanage fcontext -a -t sld_network_exec_t /usr/local/bin/sld-network 2>/dev/null \
    || semanage fcontext -m -t sld_network_exec_t /usr/local/bin/sld-network
  semanage fcontext -a -t sld_network_var_lib_t '/var/lib/sld-network(/.*)?' 2>/dev/null \
    || semanage fcontext -m -t sld_network_var_lib_t '/var/lib/sld-network(/.*)?'
  semanage fcontext -a -t sld_network_var_log_t '/var/log/sld-network(/.*)?' 2>/dev/null \
    || semanage fcontext -m -t sld_network_var_log_t '/var/log/sld-network(/.*)?'
  semanage port -a -t sld_network_port_t -p tcp 8080 2>/dev/null \
    || semanage port -m -t sld_network_port_t -p tcp 8080
  install -d -m 0755 /etc/systemd/system/sld-network.service.d
  install -m 0644 "$SRC/deploy/sld-network-selinux.conf" \
    /etc/systemd/system/sld-network.service.d/selinux.conf
  restorecon -RFv /usr/local/bin/sld-network /var/lib/sld-network /var/log/sld-network \
    /usr/libexec/sld-network >/dev/null
fi

version_lt() {
  [[ "$1" != "$2" ]] && [[ "$(printf '%s\n%s\n' "$1" "$2" | sort -V | head -1)" == "$1" ]]
}

log "Installing Restic ${RESTIC_VERSION}"
current_restic=""
if [[ -x "$RESTIC_DEST" ]]; then
  current_restic=$("$RESTIC_DEST" version 2>/dev/null | awk '{print $2}' | sed 's/^v//')
elif command -v restic >/dev/null 2>&1; then
  current_restic=$(restic version 2>/dev/null | awk '{print $2}' | sed 's/^v//')
fi

if [[ -n "$current_restic" ]] && ! version_lt "$current_restic" "$RESTIC_VERSION"; then
  log "Restic ${current_restic} already satisfies pinned ${RESTIC_VERSION}"
else
  RESTIC_TMP=$(mktemp -d)
  curl -fL --retry 3 "$RESTIC_BASE/$RESTIC_FILE" -o "$RESTIC_TMP/$RESTIC_FILE"
  curl -fsSL "$RESTIC_BASE/SHA256SUMS" -o "$RESTIC_TMP/SHA256SUMS"
  (cd "$RESTIC_TMP" && grep " $RESTIC_FILE$" SHA256SUMS | sha256sum -c -) \
    || { rm -rf "$RESTIC_TMP"; die "Restic SHA256 verification failed"; }
  install -d -m 0755 /usr/libexec/sld-network
  bzip2 -dc "$RESTIC_TMP/$RESTIC_FILE" > "$RESTIC_DEST"
  chmod 0755 "$RESTIC_DEST"
  rm -rf "$RESTIC_TMP"
  restorecon -F "$RESTIC_DEST" >/dev/null 2>&1 || true
  log "Installed managed Restic $("$RESTIC_DEST" version | awk '{print $2}') at $RESTIC_DEST"
fi

log "Installing Caddy and reverse proxy"
bash "$SRC/deploy/caddy/install-caddy.sh" "$SITE_ADDRESS"

log "Installing Cockpit module"
bash "$SRC/deploy/install-cockpit-module.sh"
systemctl enable --now cockpit.socket
systemctl restart cockpit.socket

log "Configuring firewall"
systemctl enable --now firewalld >/dev/null 2>&1 || true
firewall-cmd --permanent --remove-port=8080/tcp >/dev/null 2>&1 || true
firewall-cmd --permanent --add-service=http >/dev/null
firewall-cmd --permanent --add-service=https >/dev/null
firewall-cmd --permanent --add-service=cockpit >/dev/null
firewall-cmd --reload >/dev/null

log "Configuring startup and service state"
systemctl daemon-reload
systemctl enable sld-network.service sld-backup-mount.path
systemctl restart sld-network.service
systemctl enable --now sld-backup-mount.path
systemctl restart cockpit.socket
systemctl enable caddy.service >/dev/null 2>&1 || true

log "Verifying services"
systemctl --no-pager --full status sld-network.service caddy.service cockpit.socket \
  sld-backup-mount.path | sed -n '1,48p' || true

DOC_LINE=""
if [[ -n "$DOC_PDF" ]]; then
  DOC_LINE="  Docs    : /usr/share/doc/sld-network/$(basename "$DOC_PDF")"
fi

cat <<EOF

SLD-Network is installed.
  Product : Simple Label Designer - Network Edition (SLD-Network)
  Version : ${SLD_VERSION}
  Console : ${SITE_ADDRESS}
  Support : support@coresystem.vn
${DOC_LINE}

Caddy CA (for agents/browser trust when using tls internal):
  /etc/sld-network/caddy-root.pem

Initial admin password (fresh install):
  journalctl -u sld-network --no-pager | grep -A3 "initial admin created"

Useful commands:
  systemctl status sld-network caddy cockpit.socket sld-backup-mount.path
  /usr/local/bin/sld-network status --json --data-dir /var/lib/sld-network
  firewall-cmd --list-all
EOF
