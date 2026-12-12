#!/usr/bin/env bash
# Install and configure Caddy as the SLD-Network HTTPS entrypoint.
#
# Usage:
#   sudo ./deploy/caddy/install-caddy.sh https://sld-network.example
#   sudo ./deploy/caddy/install-caddy.sh https://sld.example.local
#
# Caddy is not in the RHEL/Alma/Rocky base repositories; it is installed from
# the @caddy/caddy COPR repository. The script also applies the SELinux file
# context and a small policy rule needed by the COPR package, which runs Caddy
# in the existing httpd_t domain (its binary is labelled httpd_exec_t).
set -euo pipefail

if [[ ${EUID} -ne 0 ]]; then
  echo "must run as root" >&2
  exit 1
fi

SITE_ADDRESS=${1:-${SLD_SITE_ADDRESS:-https://sld-network.local}}
ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
CADDYFILE_SRC="$ROOT_DIR/deploy/caddy/Caddyfile"
POLICY_DIR="$ROOT_DIR/deploy/selinux"
DROPIN_DIR=/etc/systemd/system/caddy.service.d
DROPIN="$DROPIN_DIR/sld-network.conf"
LOG_DIR=/var/log/caddy
CA_ROOT=/var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt
AGENT_CA_FILE=/etc/sld-network/caddy-root.pem

if ! command -v dnf >/dev/null 2>&1; then
  echo "dnf is required (RHEL/AlmaLinux/Rocky Linux)" >&2
  exit 1
fi

echo "== installing Caddy from COPR"
dnf install -y dnf-plugins-core
if ! dnf repolist --enabled | grep -q 'copr:copr.fedorainfracloud.org:group_caddy:caddy'; then
  dnf copr enable -y @caddy/caddy
fi
dnf install -y caddy

echo "== installing Caddyfile"
install -m 0644 "$CADDYFILE_SRC" /etc/caddy/Caddyfile

echo "== configuring site address: $SITE_ADDRESS"
install -d -m 0755 "$DROPIN_DIR"
cat >"$DROPIN" <<EOF
# Managed by deploy/caddy/install-caddy.sh
[Service]
Environment=SLD_SITE_ADDRESS=$SITE_ADDRESS
EOF
systemctl daemon-reload

echo "== preparing access log directory"
install -d -m 0750 -o caddy -g caddy "$LOG_DIR"
chown -R caddy:caddy "$LOG_DIR"

if command -v getenforce >/dev/null 2>&1 && [[ $(getenforce) != Disabled ]]; then
  echo "== applying SELinux context for $LOG_DIR"
  if command -v semanage >/dev/null 2>&1; then
    semanage fcontext -a -t httpd_log_t "$LOG_DIR(/.*)?" 2>/dev/null ||
      semanage fcontext -m -t httpd_log_t "$LOG_DIR(/.*)?" 2>/dev/null || true
    restorecon -RFv "$LOG_DIR"
  else
    echo "semanage not found; install policycoreutils-python-utils" >&2
  fi

  # The COPR caddy package has no SELinux subpackage. Its binary is labelled
  # httpd_exec_t, so Caddy runs as httpd_t. Add an explicit allow for the
  # loopback app port instead of relying on httpd_can_network_connect.
  if command -v semodule >/dev/null 2>&1 &&
     command -v checkmodule >/dev/null 2>&1 &&
     command -v semodule_package >/dev/null 2>&1 &&
     semodule -l 2>/dev/null | grep -q '^sld_network'; then
    echo "== building SELinux policy sld_caddy"
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    cp "$POLICY_DIR/sld_caddy.te" "$POLICY_DIR/sld_caddy.fc" "$tmp/"
    (
      cd "$tmp"
      make -f /usr/share/selinux/devel/Makefile sld_caddy.pp >/dev/null
      semodule -i sld_caddy.pp
    )
    echo "installed sld_caddy.pp"
  else
    echo "skipping sld_caddy policy (selinux tools or sld_network policy missing)" >&2
  fi
fi

echo "== validating Caddyfile"
runuser -u caddy -- env SLD_SITE_ADDRESS="$SITE_ADDRESS" \
  /usr/bin/caddy validate --config /etc/caddy/Caddyfile >/dev/null

echo "== firewalld"
if systemctl is-active --quiet firewalld; then
  firewall-cmd --permanent --remove-port=8080/tcp >/dev/null 2>&1 || true
  firewall-cmd --permanent --add-service=http --add-service=https >/dev/null
  firewall-cmd --reload >/dev/null
  echo "opened 80/tcp and 443/tcp; removed 8080/tcp if present"
fi

echo "== starting Caddy"
systemctl enable --now caddy
systemctl restart caddy

sleep 1
systemctl --no-pager --full status caddy | sed -n '1,8p' || true

# The app needs to read the active CA when it generates an agent config.
# Keep a world-readable copy outside /var/lib/caddy so the sld-network user
# does not need access to Caddy's private storage.
install -d -m 0755 /etc/sld-network
for _ in $(seq 1 20); do
  [[ -s "$CA_ROOT" ]] && break
  sleep 0.5
done
if [[ -s "$CA_ROOT" ]]; then
  install -m 0644 "$CA_ROOT" "$AGENT_CA_FILE"
  echo "agent CA copied to $AGENT_CA_FILE"
else
  echo "warning: Caddy CA not found at $CA_ROOT; agent config will omit caPem" >&2
fi

cat <<EOF

Caddy is installed for: $SITE_ADDRESS

Local CA root (trust this on agent/browser hosts when using 'tls internal'):
  $CA_ROOT

Agent config CA file (used by sld-network when generating agent config):
  $AGENT_CA_FILE

  Linux:
    sudo cp "$CA_ROOT" /etc/pki/ca-trust/source/anchors/sld-caddy-root.crt
    sudo update-ca-trust

  Windows (Admin):
    certutil -addstore -f Root root.crt

For an organization certificate, replace 'tls internal' in
/etc/caddy/Caddyfile with the appropriate 'tls <cert> <key>' directive.
Keep sld-network bound to 127.0.0.1:8080 and do not expose 8080.
EOF
