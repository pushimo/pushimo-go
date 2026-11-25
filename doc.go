// Package pushimo is the official Go client for the Pushimo API.
//
// Pushimo delivers notifications from your own applications, scripts and servers to your own
// connected phones. Create an API key (pak_live_…) in the pushimo.com dashboard, then:
//
//	client, err := pushimo.NewClient("", pushimo.WithSource("Shop")) // "" reads PUSHIMO_API_KEY
//	if err != nil {
//		log.Fatal(err)
//	}
//	res, err := client.Send(ctx, &pushimo.Notification{Title: "New order", Message: "Order #1042"})
//
// A successful Send means the notification was accepted and queued for delivery, not that a phone
// received it. Failed calls return a *pushimo.Error; use errors.Is with the ErrorType values
// (for example pushimo.RateLimitError) or errors.As to inspect it.
//
// Every Send carries an Idempotency-Key that is reused on automatic retries, so a retry never
// sends a notification twice.
package pushimo
