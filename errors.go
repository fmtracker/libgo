package fmtracker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// ErrorCode names why a request failed. It is an error, so that [errors.Is] can find it in an
// [*Error].
type ErrorCode string

// Codes of the /v1 API.
const (
	ErrInvalidRequest ErrorCode = "invalid_request"
	ErrUnauthorized   ErrorCode = "unauthorized"
	ErrForbidden      ErrorCode = "forbidden"
	ErrNotFound       ErrorCode = "not_found"
	ErrUsernameTaken  ErrorCode = "username_taken"
	ErrConflict       ErrorCode = "conflict" // the change would make a play that exists already
	ErrTooLarge       ErrorCode = "too_large"
	ErrRateLimited    ErrorCode = "rate_limited"
	ErrInternal       ErrorCode = "internal"
)

// Error returns the code itself.
func (c ErrorCode) Error() string { return string(c) }

// Is makes the codes of other protocols match the /v1 codes that mean the same: their rate limits
// are [ErrRateLimited], and their server failures [ErrInternal].
func (c ErrorCode) Is(target error) bool {
	switch c {
	case ErrTemporarilyUnavailable, ErrLastfmRateLimited:
		return target == ErrRateLimited
	case ErrServerError, ErrLastfmTryAgain:
		return target == ErrInternal
	default:
		return false
	}
}

// Error is a response other than a success.
type Error struct {
	// StatusCode is the HTTP status.
	StatusCode int
	// Code is the server's reason. When the body has none, as from a proxy, it follows from the
	// status, and is empty for a status without a code of its own.
	Code ErrorCode
	// Message explains the failure to a developer. It may be empty.
	Message string
	// RetryAfter is how long the server asks to wait, or 0 when it does not say.
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	message := e.Message
	if message == "" {
		message = http.StatusText(e.StatusCode)
	}
	if e.Code == "" {
		return fmt.Sprintf("fmtracker: %d: %s", e.StatusCode, message)
	}
	return fmt.Sprintf("fmtracker: %d %s: %s", e.StatusCode, e.Code, message)
}

// Unwrap returns the code, for [errors.Is].
func (e *Error) Unwrap() error {
	if e.Code == "" {
		return nil
	}
	return e.Code
}

func newError(res *http.Response, body []byte) *Error {
	e := &Error{StatusCode: res.StatusCode, RetryAfter: retryAfter(res.Header.Get("Retry-After"))}
	e.Code, e.Message = parseError(body)
	if e.Code == "" {
		e.Code = statusCode(res.StatusCode)
	}
	if location := res.Header.Get("Location"); res.StatusCode/100 == 3 && location != "" {
		e.Message = "redirected to " + location
	}
	return e
}

// parseError reads the error shape of any of the server's protocols. A body in another shape is not
// the server's, and leaves the status to speak for itself.
func parseError(body []byte) (ErrorCode, string) {
	var payload struct {
		Error       json.RawMessage `json:"error"`
		Description string          `json:"error_description"`
		Message     string          `json:"message"`
		Status      int             `json:"code"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return "", ""
	}
	// /v1: {"error": {"code": "not_found", "message": "..."}}
	var native struct {
		Code    ErrorCode `json:"code"`
		Message string    `json:"message"`
	}
	if json.Unmarshal(payload.Error, &native) == nil {
		return native.Code, native.Message
	}
	// Last.fm: {"error": 9, "message": "..."}
	var number int
	if json.Unmarshal(payload.Error, &number) == nil {
		return ErrorCode("lastfm_" + strconv.Itoa(number)), payload.Message
	}
	var text string
	if json.Unmarshal(payload.Error, &text) != nil {
		return "", ""
	}
	// ListenBrainz: {"code": 401, "error": "..."}, where the code is the status.
	if payload.Status != 0 {
		return "", text
	}
	// OAuth: {"error": "invalid_grant", "error_description": "..."}
	return ErrorCode(text), payload.Description
}

func statusCode(status int) ErrorCode {
	switch {
	case status == http.StatusBadRequest:
		return ErrInvalidRequest
	case status == http.StatusUnauthorized:
		return ErrUnauthorized
	case status == http.StatusForbidden:
		return ErrForbidden
	case status == http.StatusNotFound:
		return ErrNotFound
	case status == http.StatusConflict:
		return ErrConflict
	case status == http.StatusRequestEntityTooLarge:
		return ErrTooLarge
	case status == http.StatusTooManyRequests:
		return ErrRateLimited
	case status >= http.StatusInternalServerError:
		return ErrInternal
	default:
		return ""
	}
}

// retryAfter reads a Retry-After header, which holds seconds or a date.
func retryAfter(value string) time.Duration {
	if seconds, err := strconv.Atoi(value); err == nil {
		return max(0, time.Duration(seconds)*time.Second)
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(0, time.Until(at))
	}
	return 0
}
