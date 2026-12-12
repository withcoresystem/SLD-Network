# Contributing

SLD-Network is free software under **GPL-3.0-or-later**. Contributions are
accepted under the same license. We do not require a CLA.

## Developer Certificate of Origin

Sign off every commit:

```bash
git commit -s -m "Your change"
```

The sign-off certifies that you have the right to submit the contribution
under the project license.

## Before opening a PR

```bash
gofmt -l .
go test ./...
go vet ./...
cd web && npm ci && npm run check && npm run build
```

Keep changes focused. For UI changes, include a screenshot or short recording.
For printer, agent or connector changes, state the printer model, protocol and
test environment. Do not include credentials, customer data or lab hostnames in
commits or screenshots.

## License

By contributing, you agree that your contribution is licensed under
GPL-3.0-or-later. No proprietary exceptions are offered.
