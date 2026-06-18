// Package output handles terminal formatting (human + raw JSON), color
// detection, and the process exit-code taxonomy.
package output

import (
	"errors"
	"os"
)

// Exit codes, matching the TypeScript tool's contract.
const (
	CodeOK      = 0 // success
	CodeClient  = 1 // client/usage/config error
	CodeServer  = 2 // server returned a tool error
	CodeNetwork = 3 // connection/transport failure
)

// CodedError carries an exit code alongside the error.
type CodedError struct {
	Code int
	Err  error
}

func (e *CodedError) Error() string { return e.Err.Error() }
func (e *CodedError) Unwrap() error { return e.Err }

// Coded wraps err with an exit code.
func Coded(code int, err error) error {
	if err == nil {
		return nil
	}
	return &CodedError{Code: code, Err: err}
}

// ExitCode extracts the exit code from an error, defaulting to CodeClient.
func ExitCode(err error) int {
	if err == nil {
		return CodeOK
	}
	var ce *CodedError
	if errors.As(err, &ce) {
		return ce.Code
	}
	return CodeClient
}

// colorEnabled reports whether ANSI color should be emitted on the given
// stream, honoring NO_COLOR and TTY detection.
func colorEnabled(f *os.File) bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	if os.Getenv("MCP_NO_COLOR") != "" {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
