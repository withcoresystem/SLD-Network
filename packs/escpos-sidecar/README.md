# ESC/POS print sidecar (reference pack)

Reference implementation of the SLD print-protocol sidecar contract v2. It
accepts a neutral PNG or outlined SVG page from the agent and sends ESC/POS
raster bytes to a file, USB device or TCP printer.

## Build

```bash
go build -o sld-escpos-sidecar ./packs/escpos-sidecar
```

## Run

```bash
SIDECAR_PORT=18801 \
SIDECAR_TOKEN=print-demo-token \
./sld-escpos-sidecar
```

## Contract

```text
GET  /health
POST /print
Authorization: Bearer <SIDECAR_TOKEN>
Idempotency-Key: <jobId>
```

Request:

```json
{
  "contractVersion": 2,
  "jobId": "job_...",
  "pack": "escpos-raster",
  "target": "file:/tmp/out.bin",
  "contentType": "image/svg+xml",
  "contentEncoding": "gzip",
  "payloadBase64": "...",
  "copies": 1,
  "printer": {"dpi": 203, "name": "...", "address": "..."}
}
```

Supported content types:

- `image/png`
- `image/svg+xml` (with optional `contentEncoding: gzip`; text should be outlined)

Targets:

- `file:/path/out.bin`
- `usb:/dev/usb/lp0`
- `tcp://host:port` or `host:port`

Output:

```text
ESC @
GS v 0 0 xL xH yL yH <raster>
feed
GS V 0
```

## Note

This is a reference pack, not part of the SLD core binary. Replace the
`escposRasterImage`/`send` path with vendor SDK logic for production devices.
