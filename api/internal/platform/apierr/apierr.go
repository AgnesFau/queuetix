package apierr

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeInternal         = "internal_error"
	CodeUnavailable      = "unavailable"
	CodeInvalidRequest   = "invalid_request"
)

type Error struct {
	Status  int
	Code    string
	Message string
}

func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

func Invalid(message string) *Error {
	return New(http.StatusBadRequest, CodeInvalidRequest, message)
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

type Body struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

var errInternal = New(http.StatusInternalServerError, CodeInternal, "internal server error")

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
