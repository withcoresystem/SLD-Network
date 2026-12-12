#!/usr/bin/env bash
# Relabel SLD-Network paths for SELinux.
#
# Defaults target a production layout:
#   DATA_DIR=/var/lib/sld-network
#   LOG_DIR=/var/log/sld-network
#   BIN=/usr/local/bin/sld-network
#
# If a custom sld_network policy module is installed, custom fcontext types and
# a port type are applied as well. Otherwise standard bin_t / var_lib_t /
# var_log_t labels are used, which is correct for an unconfined service.
set -euo pipefail

if [[ ${EUID} -ne 0 ]]; then
  echo "must run as root" >&2
  exit 1
fi

DATA_DIR=${DATA_DIR:-/var/lib/sld-network}
LOG_DIR=${LOG_DIR:-/var/log/sld-network}
BIN=${BIN:-/usr/local/bin/sld-network}
SERVICE_USER=${SERVICE_USER:-sld-network}
PORT=${PORT:-8080}

if ! command -v getenforce >/dev/null 2>&1 || [[ $(getenforce 2>/dev/null) == Disabled ]]; then
  echo "SELinux is disabled; nothing to relabel."
  exit 0
fi

echo "SELinux mode: $(getenforce)"
echo "Data:  $DATA_DIR"
echo "Log:   $LOG_DIR"
echo "Bin:   $BIN"
echo "Port:  $PORT/tcp"
echo

if id "$SERVICE_USER" >/dev/null 2>&1; then
  install -dZ -m 0700 -o "$SERVICE_USER" -g "$SERVICE_USER" "$DATA_DIR"
  install -dZ -m 0750 -o "$SERVICE_USER" -g "$SERVICE_USER" "$LOG_DIR"
else
  echo "user $SERVICE_USER not found; creating directories as root"
  install -dZ -m 0700 "$DATA_DIR"
  install -dZ -m 0750 "$LOG_DIR"
fi

if command -v semodule >/dev/null 2>&1 && semodule -l 2>/dev/null | grep -q '^sld_network'; then
  echo "custom sld_network policy detected; applying custom contexts"
  if command -v semanage >/dev/null 2>&1; then
    semanage fcontext -a -t sld_network_var_lib_t "${DATA_DIR}(/.*)?" 2>/dev/null ||
      semanage fcontext -m -t sld_network_var_lib_t "${DATA_DIR}(/.*)?"
    semanage fcontext -a -t sld_network_var_log_t "${LOG_DIR}(/.*)?" 2>/dev/null ||
      semanage fcontext -m -t sld_network_var_log_t "${LOG_DIR}(/.*)?"
    if [[ -e "$BIN" ]]; then
      semanage fcontext -a -t sld_network_exec_t "$BIN" 2>/dev/null ||
        semanage fcontext -m -t sld_network_exec_t "$BIN"
    fi
    semanage port -a -t sld_network_port_t -p tcp "$PORT" 2>/dev/null || true
  else
    echo "semanage not found; install policycoreutils-python-utils" >&2
  fi
else
  echo "no sld_network policy module; using standard labels (bin_t / var_lib_t / var_log_t)"
fi

if [[ -e "$BIN" ]]; then
  restorecon -Fv "$BIN"
fi
restorecon -RFv "$DATA_DIR" "$LOG_DIR"

echo
echo "resulting contexts:"
ls -Zd "$DATA_DIR" "$LOG_DIR" "$BIN" 2>/dev/null || true
