// Package apperr defines the stable, machine-readable error contract shared by
// the desktop bridge, the HTTP API and the frontend. The frontend localises
// errors by Code; Message is an English fallback and Detail carries optional,
// already-sanitised context (for example an upstream provider message).
package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Code is a stable error identifier. Never rename an existing code: the
// frontend translation tables depend on them.
type Code string

const (
	InvalidInput          Code = "invalid_input"
	NotFound              Code = "not_found"
	Conflict              Code = "conflict"
	Busy                  Code = "busy"
	Cancelled             Code = "cancelled"
	Timeout               Code = "timeout"
	Internal              Code = "internal"
	Storage               Code = "storage_error"
	Unauthenticated       Code = "unauthenticated"
	Forbidden             Code = "forbidden"
	TooManyRequests       Code = "too_many_requests"
	ProviderNotConfigured Code = "provider_not_configured"
	ProviderKeyMissing    Code = "provider_key_missing"
	ProviderUnreachable   Code = "provider_unreachable"
	ProviderUnauthorized  Code = "provider_unauthorized"
	ProviderRateLimited   Code = "provider_rate_limited"
	ProviderBadRequest    Code = "provider_bad_request"
	ProviderError         Code = "provider_error"
	ProviderEmptyOutput   Code = "provider_empty_output"
	OutputRejected        Code = "output_rejected"
	VisionUnsupported     Code = "vision_unsupported"
	BackupPassword        Code = "backup_password"
	BackupInvalid         Code = "backup_invalid"
	NoIncomingMessage     Code = "no_incoming_message"
)

var defaultMessages = map[Code]string{
	InvalidInput:          "The request is invalid.",
	NotFound:              "The requested item does not exist.",
	Conflict:              "The item was changed by another operation.",
	Busy:                  "Another operation is still running.",
	Cancelled:             "The operation was cancelled.",
	Timeout:               "The operation timed out.",
	Internal:              "An unexpected error occurred.",
	Storage:               "Local storage is unavailable.",
	Unauthenticated:       "Please sign in first.",
	Forbidden:             "This operation is not allowed.",
	TooManyRequests:       "Too many attempts. Please wait a moment.",
	ProviderNotConfigured: "No AI provider is configured yet.",
	ProviderKeyMissing:    "The AI provider requires an API key.",
	ProviderUnreachable:   "The AI provider could not be reached.",
	ProviderUnauthorized:  "The AI provider rejected the API key.",
	ProviderRateLimited:   "The AI provider is rate limiting requests.",
	ProviderBadRequest:    "The AI provider rejected the request.",
	ProviderError:         "The AI provider returned an error.",
	ProviderEmptyOutput:   "The AI provider returned an empty response.",
	OutputRejected:        "The model output could not be turned into a usable message.",
	VisionUnsupported:     "The selected model does not support images.",
	BackupPassword:        "The backup password is incorrect.",
	BackupInvalid:         "The backup file is damaged or unsupported.",
	NoIncomingMessage:     "There is no new message from the other person yet.",
}

// Error is the single error type that crosses package boundaries.
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
	Field   string `json:"field,omitempty"`
	cause   error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Detail != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.Detail)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.cause }

// New creates an error with the default message for code.
func New(code Code) *Error {
	return &Error{Code: code, Message: defaultMessages[code]}
}

// Newf creates an error with a custom English message.
func Newf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Invalid reports a validation failure for a specific field.
func Invalid(field, message string) *Error {
	return &Error{Code: InvalidInput, Message: message, Field: field}
}

// Wrap attaches a cause that is kept for logs but never serialised.
func Wrap(code Code, cause error) *Error {
	return &Error{Code: code, Message: defaultMessages[code], cause: cause}
}

// WithDetail returns a copy carrying a sanitised detail string.
func (e *Error) WithDetail(detail string) *Error {
	if e == nil {
		return nil
	}
	clone := *e
	clone.Detail = detail
	return &clone
}

// As extracts an *Error, converting unknown errors into Internal.
func As(err error) *Error {
	if err == nil {
		return nil
	}
	var target *Error
	if errors.As(err, &target) && target != nil {
		return target
	}
	return Wrap(Internal, err)
}

// CodeOf returns the code of err, or Internal for foreign errors.
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	return As(err).Code
}

// Is reports whether err carries code.
func Is(err error, code Code) bool {
	return err != nil && CodeOf(err) == code
}

// HTTPStatus maps an error code to the status used by the HTTP API.
func HTTPStatus(code Code) int {
	switch code {
	case InvalidInput, ProviderNotConfigured, ProviderKeyMissing, VisionUnsupported, BackupPassword, BackupInvalid, NoIncomingMessage:
		return http.StatusBadRequest
	case Unauthenticated:
		return http.StatusUnauthorized
	case Forbidden:
		return http.StatusForbidden
	case NotFound:
		return http.StatusNotFound
	case Conflict, Busy:
		return http.StatusConflict
	case TooManyRequests:
		return http.StatusTooManyRequests
	case Cancelled:
		return 499
	case Timeout:
		return http.StatusGatewayTimeout
	case ProviderUnreachable, ProviderUnauthorized, ProviderRateLimited, ProviderBadRequest, ProviderError, ProviderEmptyOutput, OutputRejected:
		return http.StatusBadGateway
	default:
		return http.StatusInternalServerError
	}
}
