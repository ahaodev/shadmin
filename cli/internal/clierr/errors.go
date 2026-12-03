package clierr

import (
	"errors"
	"fmt"
	"os"
)

const (
	ExitOK          = 0
	ExitGeneric     = 1
	ExitUsage       = 2
	ExitNetwork     = 3
	ExitUnauth      = 4
	ExitForbidden   = 5
	ExitNotFound    = 6
	ExitServerError = 7
)

type CLIError struct {
	Code    int
	Message string
	Details map[string]any
}

func (e *CLIError) Error() string {
	return e.Message
}

func New(code int, msg string) *CLIError {
	return &CLIError{Code: code, Message: msg}
}

func Wrap(code int, err error, prefix string) *CLIError {
	if err == nil {
		return nil
	}
	return &CLIError{Code: code, Message: fmt.Sprintf("%s: %s", prefix, err.Error())}
}

func ExitCode(err error) int {
	if err == nil {
		return ExitOK
	}
	if ce, ok := errors.AsType[*CLIError](err); ok {
		return ce.Code
	}
	return ExitGeneric
}

func Fatal(err error) {
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, "error: "+err.Error())
	os.Exit(ExitCode(err))
}
