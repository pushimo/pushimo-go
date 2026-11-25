package pushimo

import "fmt"

// ErrorType classifies an *Error. It also works as a target for errors.Is:
//
//	if errors.Is(err, pushimo.QuotaExceededError) { … }
type ErrorType string

// Error types (CONFORMANCE.md §6).
const (
	ConfigurationError    ErrorType = "ConfigurationError"    // invalid client options, before any request
	ValidationError       ErrorType = "ValidationError"       // 400, 413, 422, or rejected locally
	AuthenticationError   ErrorType = "AuthenticationError"   // 401
	PermissionDeniedError ErrorType = "PermissionDeniedError" // 403
	QuotaExceededError    ErrorType = "QuotaExceededError"    // 402, not retried
	NotFoundError         ErrorType = "NotFoundError"         // 404, 405
	ConflictError         ErrorType = "ConflictError"         // 409
	RateLimitError        ErrorType = "RateLimitError"        // 429
	ServerError           ErrorType = "ServerError"           // 5xx or unreadable response
	ConnectionError       ErrorType = "ConnectionError"       // network failure
	TimeoutError          ErrorType = "TimeoutError"          // timed out (also matches ConnectionError)
	APIError              ErrorType = "PushimoError"          // any other HTTP error
)

func (t ErrorType) Error() string { return string(t) }

// Error is returned by every failed call.
type Error struct {
	Type ErrorType
	// Code is the API error code (quota_exceeded…) or an SDK code (timeout…).
	Code string
	// Message is the API's message when there is one: plain English, safe to show.
	Message string
	// HTTPStatus is 0 for local and network errors.
	HTTPStatus int
	Details    map[string]any
	// Field names the invalid parameter, when known.
	Field     string
	RequestID string
	// RetryAfter is in seconds (0 when absent).
	RetryAfter int
	Quota      *Quota
	// Err is the underlying cause of a network error.
	Err error
}

func (e *Error) Error() string {
	if e.HTTPStatus != 0 {
		return fmt.Sprintf("pushimo: %s (%s, HTTP %d)", e.Message, e.Code, e.HTTPStatus)
	}
	return fmt.Sprintf("pushimo: %s (%s)", e.Message, e.Code)
}

func (e *Error) Unwrap() error { return e.Err }

// Is reports whether target is this error's ErrorType (a TimeoutError is also a ConnectionError).
func (e *Error) Is(target error) bool {
	t, ok := target.(ErrorType)
	if !ok {
		return false
	}
	return t == e.Type || (t == ConnectionError && e.Type == TimeoutError) || t == APIError
}

func errorTypeForStatus(status int) ErrorType {
	switch {
	case status == 400 || status == 413 || status == 422:
		return ValidationError
	case status == 401:
		return AuthenticationError
	case status == 402:
		return QuotaExceededError
	case status == 403:
		return PermissionDeniedError
	case status == 404 || status == 405:
		return NotFoundError
	case status == 409:
		return ConflictError
	case status == 429:
		return RateLimitError
	case status >= 500:
		return ServerError
	}
	return APIError
}

func validationError(field, message string) *Error {
	return &Error{Type: ValidationError, Code: "validation_failed", Message: message, Field: field, Details: map[string]any{"field": field}}
}

func configError(code, message string) *Error {
	return &Error{Type: ConfigurationError, Code: code, Message: message}
}
