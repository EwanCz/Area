package node

import "errors"

// Failure is the error of a node that failed for a reason a client can tell
// the user in its own language: Code names the reason (`<domain>.<cause>`,
// lowercase words joined by dots, such as `discord.rate_limited`), and Err is
// the English text kept in the run next to it, for a client that does not know
// the code. Neither holds a token nor a webhook address.
type Failure struct {
	Code string
	Err  error
}

// Error is the text of Err.
func (f *Failure) Error() string { return f.Err.Error() }

// Unwrap returns Err, so errors.Is and errors.As reach what Err wraps.
func (f *Failure) Unwrap() error { return f.Err }

// Fail returns err as a Failure of the reason code.
func Fail(code string, err error) error { return &Failure{Code: code, Err: err} }

// CodeOf returns the code of the first Failure in the chain of err, or "" for
// an error that holds none.
func CodeOf(err error) string {
	var f *Failure
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}
