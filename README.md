# Pushimo Go SDK

The official Go client for the [Pushimo](https://pushimo.com) API. Send notifications from your Go
services, CLIs, jobs and servers to your own connected phones.

<p>
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/pushimo-go-demo-dark.svg">
  <img alt="Go code sends a push through the Pushimo API to your phone" src="assets/pushimo-go-demo-light.svg" width="100%">
</picture>
</p>

```go
client, err := pushimo.NewClient(os.Getenv("PUSHIMO_API_KEY"), pushimo.WithSource("Shop"))
if err != nil {
	log.Fatal(err)
}
_, err = client.Send(ctx, &pushimo.Notification{Title: "New order", Message: "Order #1042, €84.00"})
```

## Features

- Sends notifications with every field the API supports: source, title, message, priority, tap URL,
  image, metadata, deduplication key and phone targeting.
- Reads the account, plan, usage and phones behind your API key.
- `context.Context` on every call, a single `*pushimo.Error` type that works with `errors.Is` and `errors.As`.
- Safe automatic retries: one `Idempotency-Key` per send, so a retry never sends twice.
- Standard library only. Safe for concurrent use.

## Requirements

- Go 1.22 or later.
- A Pushimo account, the Pushimo app on at least one phone, and an API key from the
  [Pushimo dashboard](https://pushimo.com).

## Installation

```sh
go get github.com/pushimo/pushimo-go
```

## Quick start

```sh
export PUSHIMO_API_KEY=pak_live_…
```

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/pushimo/pushimo-go"
)

func main() {
	client, err := pushimo.NewClient("", pushimo.WithSource("My app")) // "" reads PUSHIMO_API_KEY
	if err != nil {
		log.Fatal(err)
	}
	res, err := client.Send(context.Background(), &pushimo.Notification{
		Title:   "Deployment finished",
		Message: "v2.4.1 is live",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(res.ID) // ntf_…
}
```

The notification appears on every phone linked to your account.

## Authentication

The SDK authenticates with an **API key** (`pak_live_…`), sent as `Authorization: Bearer`.

- Create, rotate and revoke keys in the pushimo.com dashboard. A rotated key keeps working for 24 hours.
- Pass the key to `NewClient`, or pass `""` and set `PUSHIMO_API_KEY`.
- The key never appears when the client is printed with `fmt` (`%v`, `%+v`, `%#v`), nor in errors.
- Your **User Key** (`PUSHIMO-…`) only links phones and cannot send. A WordPress **site key**
  (`pwk_live_…`) only works in the Pushimo WordPress plugin. `NewClient` refuses both with a
  `ConfigurationError`.

## Sending notifications

```go
res, err := client.Send(ctx, &pushimo.Notification{
	Source:    "Shop",            // required here or with WithSource
	Title:     "New order #1042", // required
	Message:   "Maria ordered 3 items\nTotal: €84.00",
	Priority:  pushimo.PriorityHigh,
	URL:       "https://shop.example.com/admin/orders/1042",
	ImageURL:  "https://shop.example.com/img/1042.png",
	Metadata:  map[string]string{"order_id": "1042"},
	DedupeKey: "order-1042-created",
	Devices:   []string{"dev_01JD3K8Z9Q4W5E6R7T8Y9V0A1D"},
})

res.ID           // ntf_…
res.SourceID     // src_…
res.Status       // "queued"
res.Deduplicated // true when DedupeKey matched an earlier send
res.Devices      // phones it was queued for
res.Quota        // *Quota, nil when the headers are absent
res.RateLimit    // *RateLimit
```

A successful send means Pushimo **accepted and queued** the notification. Delivery to the phones
happens right after, asynchronously. The API does not report per-phone delivery.

### Fields

Empty fields are not sent.

| Field | Rules |
|---|---|
| `Source` | **Required** (here or with `WithSource`). 1–100 characters. Groups notifications in the app; created on first use. Free plan: 100 new source names per month. |
| `Title` | **Required.** 1–250 characters, one line. |
| `Message` | Up to 4,000 characters. Line breaks are kept. |
| `Priority` | `PriorityLow` (quiet), `PriorityNormal` (default), `PriorityHigh` (heads-up alert with its own sound). |
| `URL` | `http://` or `https://`, up to 2,048 characters. Opened when the notification is tapped. |
| `ImageURL` | `https://` only, up to 2,048 characters. |
| `Metadata` | Up to 20 keys of 1–40 characters, values up to 500 characters. |
| `DedupeKey` | Up to 128 characters. The same key within 24 hours returns the original result and sends nothing new. |
| `Devices` | Up to 20 phone ids (`dev_…`, from `Account`). Unknown ids are ignored; if none can receive push, every phone receives it. |

Formatting: `message` may use `<b>`/`<strong>`, `<i>`/`<em>`, `<u>`, `<p>`, `<br>` and `<a href="https://…">`
links (http/https only). Every other tag is removed by the API, and links show only their text in the apps.
The API also keeps a plain-text copy for lock screens. Length limits apply after that cleaning, so they are
checked by the API, not locally.
Lengths count Unicode characters (runes).

One accepted send counts as one notification against your monthly quota, however many phones
receive it. Rejected and deduplicated sends are not counted.

## Account and usage

```go
account, err := client.Account(ctx)
if err != nil {
	return err
}
fmt.Println(account.Name, account.Plan.Name, account.Entitlements.NotificationsUsed, account.Entitlements.NotificationLimit)
for _, d := range account.Devices {
	fmt.Println(d.ID, d.Name, d.PushEnabled)
}

usage, err := client.Usage(ctx)
// usage.NotificationsUsed, usage.PeriodEnd (time.Time, UTC)
```

`PushEnabled` tells whether a send would reach that phone now. Pushimo does not report whether a
phone is online.

## Configuration

```go
client, err := pushimo.NewClient(key,
	pushimo.WithSource("Billing"),         // default source for every send
	pushimo.WithTimeout(10*time.Second),   // per attempt (default 10 s)
	pushimo.WithMaxRetries(2),             // extra attempts after a retryable failure (default 2, 0 disables)
	pushimo.WithAppInfo("billing/3.2"),    // appended to the X-Pushimo-Client header
	pushimo.WithHTTPClient(myHTTPClient),  // your own *http.Client; redirects are still never followed
)
```

The context passed to each call bounds the whole call, retries included. `WithBaseURL` exists for
local testing only and must be `https://` (or `http://localhost`).

## Error handling

Every failed call returns a `*pushimo.Error` with `Type`, `Code`, `Message` (the API's message,
safe to show), `HTTPStatus`, `Details`, `Field`, `RequestID`, `RetryAfter` and `Quota`.
When the caller's context is cancelled, the context error is returned as is.

| `ErrorType` | When |
|---|---|
| `ValidationError` | A field is invalid (checked locally, or HTTP 400, 413, 422). `Field` names it. |
| `AuthenticationError` | 401: the key is missing, malformed or unknown. |
| `PermissionDeniedError` | 403: key revoked or rotated more than 24 hours ago, account suspended, or wrong key type. |
| `QuotaExceededError` | 402: monthly quota used up. `Details["resets_at"]` says when it resets. |
| `RateLimitError` | 429 after the automatic retries. `RetryAfter` is in seconds. |
| `ConflictError` | 409: the same request or `DedupeKey` is still being processed. |
| `NotFoundError` | 404 or 405, usually a wrong base URL. |
| `ServerError` | 5xx, or a response that could not be read. |
| `ConnectionError` | Network failure. `TimeoutError` also matches `ConnectionError`. |
| `ConfigurationError` | Invalid options, missing key, or a User Key or site key. |

```go
_, err := client.Send(ctx, n)
var pe *pushimo.Error
switch {
case errors.Is(err, pushimo.QuotaExceededError):
	// Upgrade, or wait for the reset.
case errors.As(err, &pe):
	log.Printf("pushimo %s: %s (request %s)", pe.Code, pe.Message, pe.RequestID)
case err != nil:
	return err // context cancelled
}
```

## Retries and idempotency

- The SDK retries network errors, timeouts, 409, 429, 500, 502, 503 and 504, up to the maximum,
  with exponential backoff. It waits `Retry-After` when the API sends it, and stops at once when
  that is more than 60 seconds.
- It never retries 400, 401, 402, 403, 404, 405, 413 or 422.
- Every `Send` carries an `Idempotency-Key`, the same one on each retry, so a retry after a timeout
  does not create a second notification or count twice. Use `pushimo.WithIdempotencyKey("…")` to
  pass your own.
- `DedupeKey` is different: it is your business key (for example `order-1042-created`). Any send with
  the same key in the next 24 hours, from any process, returns the original result with
  `Deduplicated: true`.

## Troubleshooting

| Symptom | Check |
|---|---|
| `ConfigurationError` with code `missing_api_key` | Pass the key or set `PUSHIMO_API_KEY` for the process. |
| `AuthenticationError` | Copy the key again from the dashboard. It starts with `pak_live_`. |
| `PermissionDeniedError` with code `api_key_revoked` | The key was revoked or rotated more than 24 hours ago. Use the new key. |
| `ValidationError` on `source` with code `unprocessable` | The Free plan's 100 new source names per month are used. Use a fixed source name. |
| `res.Devices == 0` | No phone is linked, or none has push enabled. Open the Pushimo app. |

Include `RequestID` when you contact support.

## Compatibility

| SDK | Pushimo API | Go |
|---|---|---|
| 1.x | v1, API 0.10.0 or later (contract v1.9) | 1.22 – 1.24 |

The SDK follows [Semantic Versioning](https://semver.org/). New optional API fields arrive in minor
releases. Unknown response fields are ignored, so older SDK versions keep working when the API grows.

## Documentation

- Package reference: `go doc github.com/pushimo/pushimo-go`
- Pushimo docs: https://pushimo.com/docs/
- API base URL: `https://api.pushimo.com/v1/`

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md). Report vulnerabilities privately as described in
[SECURITY.md](SECURITY.md).

## License

MIT. See [LICENSE](LICENSE).
