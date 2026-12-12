// Package apierr defines the standard API error and writes it as
// {"code": "...", "message": "..."}. Every error response goes through Respond.
package apierr

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// Error codes shared across modules. Modules may define their own
// (e.g. "sold_out"); codes are lowercase snake_case.
const (
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeInternal         = "internal_error"
)

// Error is an error that is safe to show to API clients.
// Services return it (optionally wrapped with %w) to choose the HTTP status,
// code and message of the response.
type Error struct {
	Status  int
	Code    string
	Message string
}

// New returns an Error with the given HTTP status, code and client-facing message.
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Body is the JSON shape of every API error response.
type Body struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

var errInternal = New(http.StatusInternalServerError, CodeInternal, "internal server error")

// Respond aborts the request with err as the standard error body.
// If err is (or wraps) an *Error, its status, code and message are used.
// Any other error becomes a generic 500 so internal details never leak to
// clients; the full error is attached to the Gin context and shows up in
// the access log.
func Respond(c *gin.Context, err error) {
	if err == nil {
		err = errInternal
	}
	_ = c.Error(err)

	var e *Error
	if !errors.As(err, &e) {
		e = errInternal
	}
	c.AbortWithStatusJSON(e.Status, Body{Code: e.Code, Message: e.Message})
}
