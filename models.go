package pushimo

import "time"

// Priority of a notification. PriorityHigh uses a heads-up alert and its own sound; PriorityLow is quiet.
type Priority string

const (
	PriorityLow    Priority = "low"
	PriorityNormal Priority = "normal"
	PriorityHigh   Priority = "high"
)

// Notification is the input of Client.Send. Empty fields are not sent.
type Notification struct {
	// Source groups notifications in the app. Required here or with WithSource. 1–100 characters.
	Source string
	// Title is required. 1–250 characters, one line.
	Title string
	// Message is up to 4,000 characters. Line breaks are kept.
	Message string
	// Priority defaults to normal.
	Priority Priority
	// URL (http:// or https://) is opened when the notification is tapped.
	URL string
	// ImageURL must be https://.
	ImageURL string
	// Metadata: up to 20 keys of 1–40 characters, values up to 500 characters.
	Metadata map[string]string
	// DedupeKey: the same key within 24 h returns the original result and sends nothing new.
	DedupeKey string
	// Devices: up to 20 phone ids (dev_…). Only these phones receive the notification.
	Devices []string
}

// Quota is the monthly quota from the X-Pushimo-Quota-* headers. Remaining can be 0 during a
// paid plan's grace while sends are still accepted: never refuse to send because of it.
type Quota struct {
	Limit     int
	Remaining int
	Reset     time.Time
}

// RateLimit is the rate-limit window. Reset is a Unix timestamp in seconds.
type RateLimit struct {
	Limit     int
	Remaining int
	Reset     int64
}

// SendResult means the notification was accepted and queued. It does not mean a phone received it.
type SendResult struct {
	ID       string // ntf_…
	SourceID string // src_…
	Status   string // always "queued"
	// Deduplicated is true when DedupeKey matched an earlier send: nothing new was sent or counted.
	Deduplicated bool
	// Devices is the number of phones the notification was queued for (can be 0).
	Devices   int
	Quota     *Quota
	RateLimit *RateLimit
	RequestID string
}

// Entitlements are the plan period, limits and usage of the API product.
type Entitlements struct {
	Plan              string // api_free, api_pro…
	Status            string // active, grace, canceled, expired
	PeriodStart       time.Time
	PeriodEnd         time.Time
	CancelAtPeriodEnd bool
	NotificationLimit int
	SendRatePerMinute int
	NotificationsUsed int
}

// Usage is the result of Client.Usage.
type Usage struct {
	Entitlements
	RequestID string
}

// Device is a phone linked to the account.
type Device struct {
	ID       string // usable in Notification.Devices
	Name     string
	Platform string // android or ios
	Model    string
	// PushEnabled is true when a send reaches this phone right now. There is no online status.
	PushEnabled bool
}

// Plan of the account's API product.
type Plan struct {
	Key  string
	Name string
	Paid bool
}

// Account is the result of Client.Account.
type Account struct {
	ID           string
	Name         string
	Email        string
	Plan         Plan
	Entitlements Entitlements
	DeviceLimit  int
	DevicesUsed  int
	// Devices holds up to 50 phones, most recently seen first.
	Devices     []Device
	HistoryDays int
	UpgradeURL  string
	RequestID   string
}

// wire formats

type wireEntitlements struct {
	Plan              string `json:"plan"`
	Status            string `json:"status"`
	PeriodStart       string `json:"period_start"`
	PeriodEnd         string `json:"period_end"`
	CancelAtPeriodEnd bool   `json:"cancel_at_period_end"`
	Limits            struct {
		Notifications     int `json:"notifications"`
		SendRatePerMinute int `json:"send_rate_per_minute"`
	} `json:"limits"`
	Usage struct {
		Notifications int `json:"notifications"`
	} `json:"usage"`
}

func (w wireEntitlements) toModel() Entitlements {
	return Entitlements{
		Plan: w.Plan, Status: w.Status,
		PeriodStart: parseTime(w.PeriodStart), PeriodEnd: parseTime(w.PeriodEnd),
		CancelAtPeriodEnd: w.CancelAtPeriodEnd,
		NotificationLimit: w.Limits.Notifications, SendRatePerMinute: w.Limits.SendRatePerMinute,
		NotificationsUsed: w.Usage.Notifications,
	}
}

type wireAccount struct {
	Account struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	} `json:"account"`
	Plan struct {
		Key  string `json:"key"`
		Name string `json:"name"`
		Paid bool   `json:"paid"`
	} `json:"plan"`
	Entitlements wireEntitlements `json:"entitlements"`
	Devices      struct {
		Limit int `json:"limit"`
		Used  int `json:"used"`
		List  []struct {
			ID          string  `json:"id"`
			Name        string  `json:"name"`
			Platform    string  `json:"platform"`
			Model       *string `json:"model"`
			PushEnabled bool    `json:"push_enabled"`
		} `json:"list"`
	} `json:"devices"`
	HistoryDays int    `json:"history_days"`
	UpgradeURL  string `json:"upgrade_url"`
}

type wireSendResult struct {
	ID           string `json:"id"`
	SourceID     string `json:"source_id"`
	Status       string `json:"status"`
	Deduplicated bool   `json:"deduplicated"`
	Devices      int    `json:"devices"`
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}
