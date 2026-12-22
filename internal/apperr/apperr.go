// Package apperr describes errors that are shown to people and API clients.
// Texts are message keys, translated by the HTTP layer.
package apperr

import (
	"net/http"
	"time"
)

// Msg is a translatable text.
type Msg struct {
	Key    string
	Params map[string]any
}

// M makes a message from a key and name-value pairs.
func M(key string, kv ...any) Msg {
	m := Msg{Key: key}
	for i := 0; i+1 < len(kv); i += 2 {
		if m.Params == nil {
			m.Params = map[string]any{}
		}
		m.Params[kv[i].(string)] = kv[i+1]
	}
	return m
}

// Error is an expected failure with an HTTP status and a stable code.
type Error struct {
	Status     int
	Code       string
	Message    Msg
	Fields     map[string]Msg
	Permission string // the missing permission, like "org:write"
	RetryAfter time.Duration
	// Position is where a query is wrong, in UTF-16 units from the start.
	Position *int
	// Query is the letter of the wrong query if there were several.
	Query string
}

func (e *Error) Error() string { return e.Code }

// New makes an error with a message key and its parameters.
func New(status int, code, key string, kv ...any) *Error {
	return &Error{Status: status, Code: code, Message: M(key, kv...)}
}

// BadRequest means the request cannot be parsed.
func BadRequest() *Error { return New(http.StatusBadRequest, "bad_request", "err.badRequest") }

// Unauthorized means there is no valid session or token.
func Unauthorized() *Error { return New(http.StatusUnauthorized, "unauthorized", "err.unauthorized") }

// Forbidden means the role does not allow the action.
func Forbidden(permission string) *Error {
	e := New(http.StatusForbidden, "forbidden", "err.forbidden")
	e.Permission = permission
	return e
}

// NotFound means the resource does not exist or is not visible to the caller.
func NotFound() *Error { return New(http.StatusNotFound, "not_found", "err.notFound") }

// Stale means the entity was changed by someone else (If-Match).
func Stale() *Error { return New(http.StatusPreconditionFailed, "version_mismatch", "err.stale") }

// TooMany means a rate limit is exceeded.
func TooMany(retry time.Duration) *Error {
	e := New(http.StatusTooManyRequests, "rate_limited", "err.rateLimited", "minutes", int(retry.Minutes())+1)
	e.RetryAfter = retry
	return e
}

// Fields collects validation problems by field name.
type Fields map[string]Msg

// Add records the first problem of a field.
func (f Fields) Add(field, key string, kv ...any) {
	if _, ok := f[field]; !ok {
		f[field] = M(key, kv...)
	}
}

// Err returns a validation error, or nil if there are no problems.
func (f Fields) Err() error {
	if len(f) == 0 {
		return nil
	}
	e := New(http.StatusUnprocessableEntity, "validation_failed", "err.validation")
	e.Fields = f
	return e
}

// Field makes a validation error for one field.
func Field(field, key string, kv ...any) error {
	f := Fields{}
	f.Add(field, key, kv...)
	return f.Err()
}
