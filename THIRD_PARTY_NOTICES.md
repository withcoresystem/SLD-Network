# Third-party notices

SLD-Network is built with open-source software. This file is a summary; the
full license text for each component is distributed with that component or at
its upstream repository. The exact Go and npm versions are pinned in `go.mod`,
`go.sum` and `web/package-lock.json`.

## Runtime Go modules

The server and agents use Go modules under MIT, BSD-2/BSD-3, Apache-2.0,
MPL-2.0 and FreeType License terms. Key direct components include:

| Module | License |
|---|---|
| github.com/HugoSmits86/nativewebp | MIT |
| github.com/boombuler/barcode | MIT |
| github.com/fclairamb/ftpserverlib | MIT |
| github.com/fogleman/gg | MIT |
| github.com/go-pdf/fpdf | MIT |
| github.com/go-sql-driver/mysql | MPL-2.0 |
| github.com/jackc/pgx/v5 | MIT |
| github.com/jlaffaye/ftp | ISC-style |
| github.com/makiuchi-d/gozxing | MIT |
| github.com/microsoft/go-mssqldb | BSD-3-Clause |
| github.com/pkg/sftp | BSD-2-Clause |
| github.com/robfig/cron/v3 | MIT |
| github.com/spf13/afero | Apache-2.0 |
| github.com/srwiley/oksvg | BSD-3-Clause |
| github.com/srwiley/rasterx | BSD-3-Clause |
| github.com/xuri/excelize/v2 | BSD-3-Clause |
| golang.org/x/crypto, image, sys, text | BSD-3-Clause |
| modernc.org/sqlite | BSD-3-Clause; SQLite is public domain |

`github.com/golang/freetype` is used under the FreeType License option, not its
GPLv2+ alternative.

Indirect modules are pinned in `go.mod`/`go.sum` and carry their own upstream
licenses. They include MIT, BSD, Apache-2.0 and MPL-2.0 components used by the
database drivers, Azure authentication libraries and SQLite runtime.

## Frontend

The web UI uses packages under MIT, Apache-2.0, BSD-3-Clause and OFL-1.1:

| Package | License |
|---|---|
| Svelte, Vite, svelte-check, tslib | MIT / 0BSD |
| Carbon Design System Svelte packages | Apache-2.0 |
| Konva | MIT |
| Quill | BSD-3-Clause |
| bwip-js | MIT |
| @fontsource IBM Plex Sans / Mono | OFL-1.1 |
| TypeScript | Apache-2.0 |

Font texts for IBM Plex, Inter and Noto are in `LICENSES/`. Frontend package
license texts are also available in their npm packages.

## Fonts

- Noto Sans — SIL Open Font License 1.1. See `LICENSES/Noto-OFL.txt`.
- Inter — SIL Open Font License 1.1. See `LICENSES/Inter-OFL.txt`.
- IBM Plex Sans / IBM Plex Mono — SIL Open Font License 1.1. See
  `LICENSES/IBM-Plex-OFL.txt`.

## Runtime services installed by `setup.sh`

These components are installed from distribution or upstream repositories;
they are not relicensed by SLD-Network:

- Caddy — Apache-2.0.
- Cockpit — LGPL-2.1-or-later.
- Restic — BSD-2-Clause.
- SQLite — public domain.
- RHEL/AlmaLinux/Rocky packages — their respective distribution licenses.
- firewalld, SELinux policy tooling and systemd — distribution licenses.

## Build tools

- NSIS — zlib/libpng license. Used to build the Windows agent setup.
- rpm-build — GPL-family build tooling. Used to build the Linux agent RPM.
- GitHub Actions and release hosting are governed by GitHub's terms.

## Reporting

If you believe a notice is missing or incorrect, contact
support@coresystem.vn.
