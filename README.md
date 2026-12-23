# SLD-Network

**Simple Label Designer — Network Edition**  
Central label design, data, printing and backup for factory IT teams.

![SLD-Network template library with published and draft labels](assets/screenshots/templates.webp)

SLD-Network is the server edition of [Simple Label Designer](https://github.com/withcoresystem/SimpleLabelDesigner).
It turns one Linux server into a shared label platform for a factory, warehouse
or office: web-based template design, versioned storage, read-only data
connectors, role-based access, centralized print control and Restic backup.

The target deployment is a small or medium site where one or two IT
administrators cover infrastructure, printing, security and backup. It is a
single-node application: one Linux host, one application process, SQLite and
Caddy. High availability is not part of the 1.1.x design.

## Why SLD-Network

- **One place for label templates.** Design in the browser, import `.sld` or
  printer-native code, publish immutable versions and reprint from the original
  version and data snapshot.
- **Print where the printer is.** Send directly over TCP 9100, or use a Windows
  spooler, Linux CUPS, USB/serial device or protocol sidecar through an agent.
- **Read data without changing it.** Connect to SQL Server, PostgreSQL,
  MySQL/MariaDB or SQLite with a read-only account, preview rows and bind them
  to label fields.
- **Operate with a small team.** Multi-role RBAC, audit, notifications, a
  Cockpit module, TLS, SELinux policy and a single installer.
- **Recover predictably.** Restic 0.20.0 backup to local disk, NFS or SMB/CIFS,
  retention, repository checks and a staged restore workflow.
- **Integrate when needed.** REST API, outbound webhooks and a documented agent
  protocol for ERP/MES integration.

## Feature highlights

### Templates and design

- Browser-based WYSIWYG label designer with text, rich text, images, tables,
  shapes, lines, barcodes and QR codes.
- PWA-style designer workspace with schema v3 templates, optional multi-page
  authoring (off by default), bundled OpenMono Nerd font and configurable
  barcode symbology visibility.
- Template folders, tags, favorites, search, thumbnails and draft autosave.
- Immutable published versions; jobs and reprints keep the pinned version.
- Import/export `.sld`, printer-native code, PNG, JPEG, SVG and PDF where
  supported.
- Custom font upload with server-side rendering for preview and print.

![SLD-Network label designer with a fixed-asset label](assets/screenshots/designer.webp)

### Printing and agents

- Direct network printing from the server, including ZPL/TSPL native or raster
  and full-page raster output for SBPL, DPL and IPL.
- Windows agent with spooler support; Linux agent with CUPS/USB/serial support.
- Outbound HTTPS polling: no inbound port is opened on the agent host.
- Local payload queue, job lease, ACK states and `uncertain` handling when a
  print result cannot be confirmed.
- Print profiles combine connector query, filters, data formats, template and
  printer; schedules run recurring jobs.
- Sidecar protocol packs for vendor SDKs or non-SQL protocols.

### Data connectors

- Microsoft SQL Server, PostgreSQL, MySQL/MariaDB and SQLite.
- Static file connectors for CSV/TSV, JSON, Excel workbooks and Microsoft Access
  (`.mdb`/`.accdb`, optional password), with worksheet/table selection and left
  joins stored as normalized snapshots.
- Read-only queries; no writes to source systems.
- Named filters, parameterized queries, preview and field mapping.
- Print-profile data formats for dates, numbers, booleans, strings, regex
  replacement and concatenated fields.

### Administration and security

- Multi-role RBAC: Administrator, IT / Integrator, Designer, Operator, Auditor.
- Local accounts, session timeout, CSRF protection and HTTPS-only cookies.
- Append-only audit with JSONL export.
- Email, webhook and SMTP/OAuth2 notification profiles.
- Branding: display name, legal name, login message, support email, logo and
  favicon.
- Caddy HTTPS entrypoint; the application binds to `127.0.0.1:8080` only.
- SELinux policy modules for the application, Caddy and backup mounts, including
  direct outbound printer ports 9100, 515 and 631.
- firewalld integration and systemd hardening.

### Backup and recovery

- Restic 0.20.0 managed at `/usr/libexec/sld-network/restic`.
- Local, NFS or SMB/CIFS repository.
- Consistent SQLite snapshot plus assets, datasets, `secret.key`, CA material
  and SQL Server TLS material.
- Retention, repository checks and staged restore with SQLite validation.
- Disaster-recovery checklist and agent recovery guidance in the admin guide.

### Integration and operations

- REST API for templates, printers, jobs, agents, connectors, settings and
  backup.
- Agent API: heartbeat, claim, payload download and ACK over outbound HTTPS.
- Outbound webhooks for job, connector, agent and backup events.
- Cockpit module for service status, logs and host operations.
- `setup.sh` installs packages, Caddy, Cockpit, Restic, SELinux policy,
  firewall rules, systemd units and the server bundle.

## Architecture

![SLD-Network architecture: Caddy, application, SQLite, filesystem, Restic and print agents](assets/architecture.png)

```text
Browser / ERP ──HTTPS 443──▶ Caddy ──HTTP 127.0.0.1:8080──▶ sld-network
                                                             ├── SQLite
                                                             ├── /var/lib/sld-network
                                                             ├── Restic repository
                                                             └── print jobs
Print agent ──outbound HTTPS polling──▶ Caddy ──▶ sld-network
Print agent ──local device────────────▶ printer / spooler / CUPS / USB
```

Caddy is the only public listener. Agents poll outbound; they do not accept
inbound connections. The server can also print directly to a network printer.

## Download

Release binaries and the admin guide are published on
[GitHub Releases](https://github.com/withcoresystem/SLD-Network/releases/latest).

| Component | File | Notes |
|---|---|---|
| Server bundle | `sld-network-1.1.0-linux-amd64.tar.gz` | RHEL/Alma/Rocky 9/10, x86_64 |
| Windows agent | `sld-agent-1.1.0-windows-amd64-setup.exe` | Windows 10/11 x64, NSIS setup |
| Linux agent | `sld-agent-1.1.0-1.x86_64.rpm` | RHEL-family 9/10, x86_64 |
| Admin guide | [SLD-Network-Administration-Guide-1.1.0.pdf](dist/SLD-Network-Administration-Guide-1.1.0.pdf) | 73-page PDF with TOC, bookmarks, thumbnails and searchable text |
| Desktop edition | [SimpleLabelDesigner](https://github.com/withcoresystem/SimpleLabelDesigner/releases) | Separate local-first Windows/Linux workstation app |

The server bundle includes `setup.sh` and the admin guide PDF. Release assets
also include `SHA256SUMS`; verify it after download.

The desktop edition is a separate application for single-workstation, offline or
laptop-based work. It is not part of the SLD-Network server installer.

Release notes: [SLD-Network v1.1.0](dist/RELEASE_NOTES.md).

> Binaries are unsigned in 1.1.x. Verify the published SHA256 checksum before
> installation.

## Quick start

### Server

```bash
tar -xzf sld-network-1.1.0-linux-amd64.tar.gz
cd sld-network-1.1.0-linux-amd64
sudo ./setup.sh --site-address https://sld.example.local
```

On a fresh install, retrieve the generated admin password:

```bash
sudo journalctl -u sld-network --no-pager | grep -A3 "initial admin created"
```

Open `https://sld.example.local`, sign in as `sldadmin` and change the password.
For TLS trust, distribute the Caddy CA from
`/etc/sld-network/caddy-root.pem` or install an organization certificate.

### Windows agent

Create an agent in **Print → Agents**, download `agent-config.json`, then run
the setup as Administrator:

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

The [admin guide PDF](dist/SLD-Network-Administration-Guide-1.1.0.pdf) contains
the complete installation, printing, connector, backup, security and
troubleshooting procedures.

## Repository layout

```text
.
├── README.md
├── LICENSE / NOTICE / THIRD_PARTY_NOTICES.md / LICENSES/
├── SECURITY.md / TRADEMARKS.md / CONTRIBUTING.md
├── assets/                     README screenshots and architecture image
├── dist/                       standalone admin guide PDF
├── cmd/                        server, agent, backup mount and PDF spike
├── internal/                   Go server, agent, rendering, printing, data
├── web/                        Svelte/Carbon web UI and embedded build output
├── deploy/                     systemd, Caddy, SELinux, Cockpit, agent scripts
├── packaging/                  server bundle, Windows NSIS and RPM build
├── packs/escpos-sidecar/       ESC/POS sidecar reference pack
├── setup.sh                    unified server installer
├── Makefile
└── go.mod / go.sum
```

This repository contains source code and user-facing material only. Private
design, validation and lab documents are not published here.

## Build from source

Requirements: Go 1.26+, Node.js/npm, and the platform tools for the package you
build (`makensis` for Windows setup, `rpm-build` for RPM).

```bash
make web
make build
make test
make vet
make check-web
```

Build release artifacts:

```bash
make package-server
make agent
make package-rpm
make agent-windows
make package-windows
```

`make package-server` embeds the PDF from `dist/` into the bundle. Package
outputs go to `dist/` and are not committed, except the standalone admin guide
PDF.

## Supported baseline

```text
Server OS : RHEL, AlmaLinux, Rocky Linux 9/10, x86_64
Server    : one Linux host, one sld-network process, SQLite, Caddy
Browser   : current Chrome/Edge/Firefox
Agents    : Windows 10/11 x64, RHEL-family Linux x86_64
Printing  : network TCP 9100 / LPD 515 / IPP 631, Windows spooler, CUPS, USB/serial, sidecar
Protocols : ZPL, TSPL, SBPL, DPL, IPL, sidecar
Backup    : Restic 0.20.0, local path, NFS or SMB/CIFS
```

SLD-Network does not provide high availability or multi-site clustering. Plan
backup, restore and spare-host recovery.

## Security

- Report vulnerabilities privately to **support@coresystem.vn**.
- Read [SECURITY.md](SECURITY.md) before opening a public issue.
- Do not commit agent tokens, backup passwords, customer data or lab hostnames.

## License

SLD-Network is licensed under **GPL-3.0-or-later**. See [LICENSE](LICENSE),
[NOTICE](NOTICE) and [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

Font and selected frontend license texts are in [LICENSES](LICENSES/). Project
names and logos are covered by [TRADEMARKS.md](TRADEMARKS.md).

## Support

**CORESYSTEM VN**  
Email: support@coresystem.vn  
Repository: https://github.com/withcoresystem/SLD-Network
