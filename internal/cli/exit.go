package cli

import (
	"errors"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// Exit codes are part of the public CLI contract (C-03).
const (
	ExitOK        = 0
	ExitError     = 1
	ExitUsage     = 2
	ExitNameTaken = 3
	ExitNotFound  = 4
	ExitForbidden = 5
	ExitWaits     = 6 // an AI agent asked for it, and a person has to accept
)

// usageError marks an error caused by how the command was typed.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

// exitCode is the single place where errors become exit codes.
func exitCode(err error) int {
	var usage usageError
	var failure *client.Error
	switch {
	case err == nil:
		return ExitOK
	case errors.As(err, &usage):
		return ExitUsage
	case errors.As(err, &failure):
		return exitCodeOf(failure.Code)
	default:
		return ExitError
	}
}

func exitCodeOf(code apiv1.ErrorCode) int {
	switch code {
	case apiv1.InvalidRequest, apiv1.AmbiguousName, apiv1.WeakPassword:
		return ExitUsage
	case apiv1.NameTaken:
		return ExitNameTaken
	case apiv1.NotFound:
		return ExitNotFound
	case apiv1.ApprovalRequired:
		return ExitWaits
	case apiv1.ReadOnly, apiv1.Unauthorized, apiv1.Forbidden, apiv1.LastAdmin, apiv1.TooManyAttempts:
		return ExitForbidden
	default:
		return ExitError
	}
}
