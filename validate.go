package pushimo

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

var deviceID = regexp.MustCompile(`^dev_[0-9A-HJKMNP-TV-Z]{26}$`)

type sendBody struct {
	Source    string            `json:"source"`
	Title     string            `json:"title"`
	Message   string            `json:"message,omitempty"`
	Priority  Priority          `json:"priority,omitempty"`
	URL       string            `json:"url,omitempty"`
	ImageURL  string            `json:"image_url,omitempty"`
	Metadata  map[string]string `json:"metadata,omitempty"`
	DedupeKey string            `json:"dedupe_key,omitempty"`
	Devices   []string          `json:"devices,omitempty"`
}

// buildSendBody checks what the API's HTML-to-text cleaning cannot change (CONFORMANCE.md §4).
// Text length limits are left to the API, which measures them after cleaning.
func buildSendBody(n *Notification, defaultSource string) (*sendBody, error) {
	if n == nil {
		return nil, validationError("title", "title is required.")
	}
	source := n.Source
	if source == "" {
		source = defaultSource
	}
	if strings.TrimSpace(source) == "" {
		return nil, validationError("source", "source is required: set Notification.Source or use WithSource.")
	}
	if strings.TrimSpace(n.Title) == "" {
		return nil, validationError("title", "title is required.")
	}
	for field, v := range map[string]string{"source": source, "title": n.Title, "message": n.Message, "dedupe_key": n.DedupeKey} {
		if !utf8.ValidString(v) {
			return nil, validationError(field, field+" must be valid UTF-8.")
		}
	}
	switch n.Priority {
	case "", PriorityLow, PriorityNormal, PriorityHigh:
	default:
		return nil, validationError("priority", "priority must be one of: low, normal, high.")
	}
	if n.URL != "" && !validURL(n.URL, false) {
		return nil, validationError("url", "url must be an http:// or https:// URL.")
	}
	if n.ImageURL != "" && !validURL(n.ImageURL, true) {
		return nil, validationError("image_url", "image_url must be an https:// URL.")
	}
	if len(n.Metadata) > 20 {
		return nil, validationError("metadata", "metadata can have at most 20 keys.")
	}
	for k, v := range n.Metadata {
		if l := utf8.RuneCountInString(k); l < 1 || l > 40 {
			return nil, validationError("metadata", "metadata keys must be 1 to 40 characters.")
		}
		if !utf8.ValidString(k) || !utf8.ValidString(v) {
			return nil, validationError("metadata", "metadata must be valid UTF-8.")
		}
	}
	if utf8.RuneCountInString(n.DedupeKey) > 128 {
		return nil, validationError("dedupe_key", "dedupe_key must be between 1 and 128 characters.")
	}
	if len(n.Devices) > 20 {
		return nil, validationError("devices", "devices must be a list of at most 20 device ids (dev_…).")
	}
	for _, id := range n.Devices {
		if !deviceID.MatchString(id) {
			return nil, validationError("devices", "devices must contain device ids like dev_01H….")
		}
	}
	body := &sendBody{
		Source: source, Title: n.Title, Message: n.Message, Priority: n.Priority, URL: n.URL,
		ImageURL: n.ImageURL, DedupeKey: n.DedupeKey,
	}
	if n.Metadata != nil {
		body.Metadata = n.Metadata
	}
	if len(n.Devices) > 0 {
		body.Devices = append([]string(nil), n.Devices...)
	}
	return body, nil
}

func validURL(s string, httpsOnly bool) bool {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Hostname() == "" || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if httpsOnly {
		return scheme == "https"
	}
	return scheme == "http" || scheme == "https"
}
