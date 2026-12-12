# SLD-Network v1.0.0

**Tag:** `v1.0.0`  
**Release date:** 12 December 2026  
**Product:** Simple Label Designer — Network Edition  
**License:** GPL-3.0-or-later

SLD-Network 1.0.0 is the first public release of the server edition of
[Simple Label Designer](https://github.com/withcoresystem/SimpleLabelDesigner).
It provides a single Linux server for shared label templates, read-only data
connectors, role-based administration, centralized print control and Restic
backup.

## Highlights

- **Central template library** with folders, tags, favorites, search,
  thumbnails, draft autosave and immutable published versions.
- **Browser-based label designer** with text, rich text, images, tables, shapes,
  lines, barcodes, QR codes and custom font upload.
- **Print agents** for Windows spooler, Linux CUPS, USB/serial devices and
  protocol sidecars. Agents poll outbound HTTPS, keep a local payload queue and
  report `sent`, `failed` or `uncertain`.
- **Read-only data connectors** for Microsoft SQL Server, PostgreSQL,
  MySQL/MariaDB and SQLite, with named filters, parameterized queries, preview
  and field mapping.
- **Print profiles and schedules** that combine connector query, filters, data
  formats, template and printer.
- **Multi-role RBAC** with Administrator, IT / Integrator, Designer, Operator
  and Auditor roles.
- **Audit, notifications and branding**: append-only audit with JSONL export,
  email/webhook/SMTP notifications and configurable login branding.
- **Restic 0.20.0 backup** to local disk, NFS or SMB/CIFS with retention,
  repository checks and staged SQLite-validated restore.
- **Caddy TLS, SELinux policy, firewalld and systemd hardening** applied by the
  unified `setup.sh` installer.
- **Cockpit module** for service status, logs and host operations.
- **REST API and agent protocol** for ERP/MES and custom integrations.

## Release assets

| Asset | Description |
|---|---|
| `sld-network-1.0.0-linux-amd64.tar.gz` | Server bundle for RHEL/Alma/Rocky 9/10 x86_64; includes `setup.sh` and the admin guide PDF |
| `sld-agent-1.0.0-windows-amd64-setup.exe` | Windows 10/11 x64 print agent setup (NSIS) |
| `sld-agent-1.0.0-1.x86_64.rpm` | Linux print agent RPM for RHEL-family 9/10 x86_64 |
| `SLD-Network-Administration-Guide-1.0.0.pdf` | 67-page administration guide with TOC, bookmarks, thumbnails and searchable text |
| `SHA256SUMS` | SHA256 checksums for all release assets |

The administration guide is also available as a release asset:
[SLD-Network-Administration-Guide-1.0.0.pdf](https://github.com/withcoresystem/SLD-Network/releases/download/v1.0.0/SLD-Network-Administration-Guide-1.0.0.pdf).

## Installation

### Server

```bash
tar -xzf sld-network-1.0.0-linux-amd64.tar.gz
cd sld-network-1.0.0-linux-amd64
sudo ./setup.sh --site-address https://sld.example.local
```

Retrieve the generated administrator password on a fresh install:

```bash
sudo journalctl -u sld-network --no-pager | grep -A3 "initial admin created"
```

Open the console, sign in as `admin` and change the password immediately. The
admin guide PDF contains the full installation, TLS, SELinux, firewall, printer,
connector, backup and recovery procedures.

### Windows agent

Create an agent in **Print → Agents**, download `agent-config.json`, then run the
setup as Administrator:

```powershell
.\sld-agent-1.0.0-windows-amd64-setup.exe /S /CONFIG=C:\temp\agent-config.json
```

### Linux agent

```bash
sudo dnf install -y ./sld-agent-1.0.0-1.x86_64.rpm
sudo install -m 0600 -o sld-agent -g sld-agent \
  ./agent-config.json /etc/sld-agent/config.json
sudo systemctl enable --now sld-agent
```

## Verification

Download `SHA256SUMS` from the same release and verify the files before
installing:

```bash
sha256sum -c SHA256SUMS
```

The 1.0.0 binaries are **not code-signed**. SHA256 is the integrity mechanism
for this release. Verify the checksum from the release page before running any
installer.

## Upgrade notes

SLD-Network 1.0.0 is the first public release. There is no supported upgrade
path from pre-release or private builds.

For future 1.0.x upgrades:

1. Take a verified Restic backup.
2. Read the new release notes and check agent compatibility.
3. Schedule a maintenance window.
4. Install the new server bundle.
5. Verify services, health, templates, printers and agents.
6. Submit a test print and confirm the next backup run.

## Known limitations

- Single-node design; no high availability, multi-site clustering or automatic
  failover.
- No auto-update for the server or agents.
- Agent transport is outbound HTTPS polling; there is no WebSocket transport or
  mutual TLS in 1.0.x.
- NFS backup mounts use `sec=sys`; NFS Kerberos is not supported. SMB/CIFS
  Kerberos with keytab is supported.
- Restic is pinned to 0.20.0. Override only after testing.
- No Authenticode or GPG signing yet; use the published SHA256 checksums.

## Documentation

- [Administration guide PDF](https://github.com/withcoresystem/SLD-Network/releases/download/v1.0.0/SLD-Network-Administration-Guide-1.0.0.pdf)
- [Repository README](https://github.com/withcoresystem/SLD-Network/blob/v1.0.0/README.md)
- [Security policy](https://github.com/withcoresystem/SLD-Network/blob/v1.0.0/SECURITY.md)
- [Third-party notices](https://github.com/withcoresystem/SLD-Network/blob/v1.0.0/THIRD_PARTY_NOTICES.md)

## Desktop edition

For a standalone local-first workstation, use
[Simple Label Designer](https://github.com/withcoresystem/SimpleLabelDesigner).
The desktop edition is a separate application and is not part of the
SLD-Network server installer.

## Support

**CORESYSTEM VN**  
Email: support@coresystem.vn  
Repository: https://github.com/withcoresystem/SLD-Network
