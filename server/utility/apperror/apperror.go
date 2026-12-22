// Package apperror is the one error model for business failures that reach
// API clients. Each constructor fixes the public error code, keeps the gerror
// stack of its caller, and stores the message as a format with separate
// arguments: the response middleware translates the format text as the i18n
// key and formats the arguments into the translation, so a message that names
// a value is written once with verbs (for example "order %s was not found")
// and never concatenated.
package apperror

import (
	"errors"
	"fmt"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

// Public codes. HTTP status follows the code: invalid input and rule
// violations are 400, not found 404, conflict 409, forbidden 403 and
// unauthenticated 401; Invariant is an internal 500 whose message is logged
// and replaced by the generic one.
var (
	CodeInvalidInput    = gcode.CodeInvalidParameter
	CodeRuleViolation   = gcode.CodeBusinessValidationFailed
	CodeNotFound        = gcode.CodeNotFound
	CodeConflict        = gcode.New(409, "Conflict", nil)
	CodeForbidden       = gcode.CodeSecurityReason
	CodeUnauthenticated = gcode.CodeNotAuthorized
	CodeInvariant       = gcode.CodeInternalError
)

// InvalidInput reports a malformed or out-of-range request value.
func InvalidInput(format string, args ...any) error {
	return gerror.NewCodeSkipf(CodeInvalidInput, 1, format, args...)
}

// RuleViolation reports a well-formed request that a business rule rejects.
func RuleViolation(format string, args ...any) error {
	return gerror.NewCodeSkipf(CodeRuleViolation, 1, format, args...)
}

// NotFound reports a record that does not exist or is no longer available.
func NotFound(format string, args ...any) error {
	return gerror.NewCodeSkipf(CodeNotFound, 1, format, args...)
}

// Conflict reports a stale row version or a state that changed concurrently:
// the client can refresh and retry.
func Conflict(format string, args ...any) error {
	return gerror.NewCodeSkipf(CodeConflict, 1, format, args...)
}

// ConflictWith is Conflict carrying the latest record, so the caller can continue
// from it without another read. The detail reaches API clients as data.
func ConflictWith(detail any, format string, args ...any) error {
	return gerror.NewCodeSkipf(gcode.New(CodeConflict.Code(), CodeConflict.Message(), detail), 1, format, args...)
}

// Forbidden reports an authenticated actor without the required scope.
func Forbidden(format string, args ...any) error {
	return gerror.NewCodeSkipf(CodeForbidden, 1, format, args...)
}

// Unauthenticated reports a request without a valid session.
func Unauthenticated(format string, args ...any) error {
	return gerror.NewCodeSkipf(CodeUnauthenticated, 1, format, args...)
}

// Invariant reports an internal inconsistency; clients see only the generic
// internal error message.
func Invariant(format string, args ...any) error {
	return gerror.NewCodeSkipf(CodeInvariant, 1, format, args...)
}

// WrapInvalidInput keeps cause for logs and errors.Is while reporting format
// as an invalid-input message.
func WrapInvalidInput(cause error, format string, args ...any) error {
	return gerror.WrapCodeSkipf(CodeInvalidInput, 1, cause, format, args...)
}

// WrapRuleViolation keeps cause while reporting format as a rule violation.
func WrapRuleViolation(cause error, format string, args ...any) error {
	return gerror.WrapCodeSkipf(CodeRuleViolation, 1, cause, format, args...)
}

// HTTPStatus returns the HTTP status for a public code; ok is false for codes
// outside this model.
func HTTPStatus(code gcode.Code) (status int, ok bool) {
	switch code.Code() {
	case CodeInvalidInput.Code(), CodeRuleViolation.Code(),
		gcode.CodeValidationFailed.Code(), gcode.CodeMissingParameter.Code(),
		gcode.CodeInvalidRequest.Code():
		return 400, true
	case CodeUnauthenticated.Code():
		return 401, true
	case CodeForbidden.Code():
		return 403, true
	case CodeNotFound.Code():
		return 404, true
	case CodeConflict.Code():
		return 409, true
	}
	return 0, false
}

// PublicMessage finds the message of the error that set the public code.
// GoFrame wrappers inherit the code and implement gerror.ITextArgs with their
// own context text, so the outermost layer would show "load order" instead of
// the business message; the originating layer is the deepest one in the chain
// that carries the same code and a text.
func PublicMessage(err error, code gcode.Code) (format string, args []any, ok bool) {
	walk(err, 0, func(layer error) {
		textArgs, matches := layer.(gerror.ITextArgs)
		if !matches || textArgs.Text() == "" || gerror.Code(layer).Code() != code.Code() {
			return
		}
		format, args, ok = textArgs.Text(), textArgs.Args(), true
	})
	return format, args, ok
}

func walk(err error, depth int, visit func(error)) {
	if err == nil || depth >= 64 {
		return
	}
	visit(err)
	switch unwrapped := err.(type) {
	case interface{ Unwrap() []error }:
		for _, next := range unwrapped.Unwrap() {
			walk(next, depth+1, visit)
		}
	case interface{ Unwrap() error }:
		walk(unwrapped.Unwrap(), depth+1, visit)
	default:
		if next := errors.Unwrap(err); next != nil {
			walk(next, depth+1, visit)
		}
	}
}

// Message 是给调用方看的完整文字。
func Message(err error) string {
	if format, args, ok := PublicMessage(err, gerror.Code(err)); ok {
		if len(args) == 0 {
			return format
		}
		return fmt.Sprintf(format, args...)
	}
	return err.Error()
}
