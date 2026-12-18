package driver

import (
	"errors"
	"fmt"
)

type Error struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
	Wrapped error          `json:"-"`
}

func (e *Error) Error() string {
	if e.Wrapped != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Wrapped)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.Wrapped }

const (
	CodeInvalidRequest      = "invalid_request"
	CodeNotFound            = "not_found"
	CodeInvalidDSN          = "invalid_dsn"
	CodeUnsupportedScheme   = "unsupported_scheme"
	CodeConnectFailed       = "connect_failed"
	CodeNotConnected        = "not_connected"
	CodeQueryFailed         = "query_failed"
	CodeReadOnlyViolation   = "read_only_violation"
	CodeCanceled            = "canceled"
	CodeTimeout             = "timeout"
	CodeUnknownTable        = "unknown_table"
	CodeUnknownColumn       = "unknown_column"
	CodeInvalidIdentifier   = "invalid_identifier"
	CodePermissionDenied    = "permission_denied"
	CodeConstraintViolation = "constraint_violation"
	CodeNoPrimaryKey        = "no_primary_key"
	CodeAmbiguousUpdate     = "ambiguous_update"
	CodeUnsupported         = "unsupported"
	CodeUnauthenticated     = "unauthenticated"
	CodeUpstream            = "upstream_failed"
	CodeAINotConfigured     = "ai_not_configured"
	CodeAIKeyInvalid        = "ai_key_invalid"
	CodeAIOutOfCredit       = "ai_out_of_credit"
	CodeAIRateLimited       = "ai_rate_limited"
	CodeAIModelUnsupported  = "ai_model_unsupported"
	CodeInternal            = "internal"
)

func newError(code, msg string, wrapped error) *Error {
	return &Error{Code: code, Message: msg, Wrapped: wrapped}
}

func Errf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

func Wrap(code string, wrapped error, format string, args ...any) *Error {
	return newError(code, fmt.Sprintf(format, args...), wrapped)
}

func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return CodeInternal
}
