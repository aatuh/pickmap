package pickmap

import "fmt"

// ErrCode classifies error categories.
type ErrCode string

// ErrCode values.
const (
	ErrInvalidSource ErrCode = "invalid_source"
	ErrMissing       ErrCode = "missing_required"
	ErrBadType       ErrCode = "bad_type"
	ErrDecode        ErrCode = "decode_error"
	ErrBodyTooLarge  ErrCode = "body_too_large"
	ErrInvalidConfig ErrCode = "invalid_config"
)

// PathError is a rich error with a JSON-pointer-like path.
type PathError struct {
	Code ErrCode
	Path string
	Msg  string
	Err  error
}

// Error returns the error message.
//
// Returns:
//   - string: The error message.
func (e *PathError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s at %s: %s: %v",
			e.Code, e.Path, e.Msg, e.Err)
	}
	return fmt.Sprintf("%s at %s: %s", e.Code, e.Path, e.Msg)
}

// Unwrap returns the wrapped error.
//
// Returns:
//   - error: The wrapped error.
func (e *PathError) Unwrap() error { return e.Err }

// wrapErr wraps an error with a path and code.
func wrapErr(
	path string, code ErrCode, cause error, msg string,
) *PathError {
	return &PathError{Code: code, Path: path, Msg: msg, Err: cause}
}
