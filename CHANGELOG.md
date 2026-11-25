# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/).

## [1.0.0] - Unreleased

### Added

- `Client.Send` for `POST /v1/push` with every supported field: `Source`, `Title`, `Message`, `Priority`, `URL`, `ImageURL`, `Metadata`, `DedupeKey`, `Devices`.
- `Client.Account` (`GET /v1/account`) and `Client.Usage` (`GET /v1/usage`).
- `*pushimo.Error` with `ErrorType` values usable with `errors.Is`.
- Automatic retries for network errors, timeouts, 409, 429 and 5xx, with one `Idempotency-Key` per send. `context.Context` on every call.
- Standard library only. Requires Pushimo API 0.10.0 or later (contract v1.9).
