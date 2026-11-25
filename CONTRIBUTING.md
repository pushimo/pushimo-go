# Contributing

Thank you for helping improve the Pushimo Go SDK.

## Before you start

- Bugs and feature ideas: open an issue first, so we can agree on the approach.
- The SDK only exposes what the Pushimo API supports. New API features land in the API first.
- Security problems: follow [SECURITY.md](SECURITY.md), not a public issue.

## Development

```sh
go mod download
```

Run every check before opening a pull request:

```sh
gofmt -l .
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@2025.1.1 ./...
go test -race ./...
```

Tests use a mock transport and never call the real API. Do not add tests that need real credentials.

## Shared test fixtures

`testdata/cases.json` is a copy of the shared conformance fixtures used by every official Pushimo SDK.
Do not edit it here: changes to behaviour are made in the shared specification first, then synced to every SDK.

## Pull requests

- One topic per pull request, with tests.
- Update `CHANGELOG.md` under "Unreleased".
- Keep the public API backward compatible within a major version.
