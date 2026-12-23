# SLD-Network v1.1.0

**Tag:** `v1.1.0`  
**Release date:** 23 December 2026  
**Product:** Simple Label Designer — Network Edition  
**License:** GPL-3.0-or-later

SLD-Network 1.1.0 is a feature release for the server edition of
[Simple Label Designer](https://github.com/withcoresystem/SimpleLabelDesigner).
It brings the PWA-style web designer, schema v3 and multi-page templates,
static file connectors with table joins, additional label-printer protocols and
an extensive documentation refresh.

## Highlights

- **PWA-style web designer** with compact properties, cleaner canvas controls,
  draft thumbnail fallback and revised navigation.
- **Template schema v3** (`pages[]`) with optional multi-page authoring (off by
  default through `sld.multiPage`). Existing schema v2 templates migrate
  automatically on load/import and are saved as v3.
- **OpenMono Nerd** bundled font with offline character/icon picker, plus
  configurable barcode symbology visibility through `sld.enabledBarcodes`.
- **Static file connectors** for CSV/TSV, JSON, Excel workbooks and Microsoft
  Access (`.mdb`/`.accdb`, optional database password), with worksheet/table
  selection and left joins. Selected data is stored as a normalized JSON
  snapshot so no Access/Excel driver is needed on the server.
- **Designer Data panel** previews sample rows from saved connectors for field
  binding. Connectors own source files/queries; Print profiles own data formats,
  schedules and output routing.
- **New printer protocols:** full-page raster output for SATO **SBPL**, Datamax
  **DPL** and Intermec **IPL**, in addition to ZPL/TSPL native or raster output.
- **SELinux policy update:** direct outbound connections are allowed for printer
  ports 9100 (raw TCP), 515 (LPD) and 631 (IPP).
- **Administrator bootstrap username** changed from `admin` to `sldadmin`.
- **Workflow and UI fixes**: print profile prerequisite dialog, template
  thumbnail fallback, designer layout/properties polish and restored PDF/print
  output consistency.
- **Administration guide 1.1.0**: redesigned cover with Code 128 barcode and
  rebalanced Mermaid diagrams for readable Markdown and PDF layouts (73 pages).

## Release assets

| Asset | Description |
|---|---|
| `sld-network-1.1.0-linux-amd64.tar.gz` | Server bundle for RHEL/Alma/Rocky 9/10 x86_64; includes `setup.sh` and the admin guide PDF |
| `sld-agent-1.1.0-windows-amd64-setup.exe` | Windows 10/11 x64 print agent setup (NSIS) |
| `sld-agent-1.1.0-1.x86_64.rpm` | Linux print agent RPM for RHEL-family 9/10 x86_64 |
| `SLD-Network-Administration-Guide-1.1.0.pdf` | 73-page administration guide with TOC, bookmarks, thumbnails and searchable text |
| `SHA256SUMS` | SHA256 checksums for all release assets |

The administration guide is also available as a release asset:
[SLD-Network-Administration-Guide-1.1.0.pdf](https://github.com/withcoresystem/SLD-Network/releases/download/v1.1.0/SLD-Network-Administration-Guide-1.1.0.pdf).

## Installation

### Server

```bash
tar -xzf sld-network-1.1.0-linux-amd64.tar.gz
cd sld-network-1.1.0-linux-amd64
sudo ./setup.sh --site-address https://sld.example.local
```

Retrieve the generated administrator password on a fresh install:

```bash
sudo journalctl -u sld-network --no-pager | grep -A3 "initial admin created"
```

Open the console, sign in as `sldadmin` and change the password immediately. The
admin guide PDF contains the full installation, TLS, SELinux, firewall, printer,
connector, backup and recovery procedures.

### Windows agent

Create an agent in **Print → Agents**, download `agent-config.json`, then run the
setup as Administrator:

```powershell
.\sld-agent-1.1.0-windows-amd64-setup.exe /S /CONFIG=C:\temp\agent-config.json
```

### Linux agent

```bash
sudo dnf install -y ./sld-agent-1.1.0-1.x86_64.rpm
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

The 1.1.0 binaries are **not code-signed**. SHA256 is the integrity mechanism
for this release. Verify the checksum from the release page before running any
installer.

## Upgrade notes (from 1.0.0)

Existing users, templates, connectors, printers, agents and settings are
preserved by the 1.1.0 server upgrade. Before upgrading:

1. Take a verified Restic backup.
2. Read these release notes and check agent compatibility.
3. Schedule a maintenance window.
4. Install the new server bundle.
5. Verify services, health, templates, printers and agents.
6. Submit a test print and confirm the next backup run.

Additional notes:

- Existing `schemaVersion: 2` single-page templates migrate automatically on
  load/import. Review migrated templates and publish a new version after
  checking page size, DPI and layout.
- Upgrade Windows/Linux agents together with the server when using new printer
  protocols or shared configuration.
- Static file connector snapshots are stored on the server. If a source file
  changed outside SLD-Network, edit the connector and re-upload/regenerate its
  snapshot.
- Review custom SELinux port mappings if you used non-standard printer or
  database ports.

## Known limitations

- Single-node design; no high availability, multi-site clustering or automatic
  failover.
- No auto-update for the server or agents.
- Agent transport is outbound HTTPS polling; there is no WebSocket transport or
  mutual TLS in 1.1.x.
- NFS backup mounts use `sec=sys`; NFS Kerberos is not supported. SMB/CIFS
  Kerberos with keytab is supported.
- Restic is pinned to 0.20.0. Override only after testing.
- No Authenticode or GPG signing yet; use the published SHA256 checksums.
- The bootstrap administrator password is generated on first start; change
  `sldadmin` credentials immediately and keep SMTP/TLS settings site-specific.

## Documentation

- [Administration guide PDF](https://github.com/withcoresystem/SLD-Network/releases/download/v1.1.0/SLD-Network-Administration-Guide-1.1.0.pdf)
- [Repository README](https://github.com/withcoresystem/SLD-Network/blob/v1.1.0/README.md)
- [Security policy](https://github.com/withcoresystem/SLD-Network/blob/v1.1.0/SECURITY.md)
- [Third-party notices](https://github.com/withcoresystem/SLD-Network/blob/v1.1.0/THIRD_PARTY_NOTICES.md)

## Desktop edition

For a standalone local-first workstation, use
[Simple Label Designer](https://github.com/withcoresystem/SimpleLabelDesigner).
The desktop edition is a separate application and is not part of the
SLD-Network server installer.

## Support

**CORESYSTEM VN**  
Email: support@coresystem.vn  
Repository: https://github.com/withcoresystem/SLD-Network
