package instance

import (
	"errors"
	"fmt"
)

// Code classifies an error. The values are those of the public API.
type Code string

// The error codes.
const (
	CodeInvalid     Code = "invalid_request"
	CodeReadOnly    Code = "read_only" // not created by VirtualFleet (ADR-0008)
	CodeNotFound    Code = "not_found"
	CodeNameTaken   Code = "name_taken"
	CodeAmbiguous   Code = "ambiguous_name"
	CodeBusy        Code = "operation_in_progress"
	CodeUnavailable Code = "engine_unavailable"
	CodePortInUse   Code = "port_in_use"
	CodeDomainInUse Code = "domain_in_use"
	CodeLocalState  Code = "local_state"    // replicas would share files
	CodeRestart     Code = "restart_needed" // and nobody agreed to it
	CodeProtected   Code = "protected"      // against deletion
	CodeInUse       Code = "in_use"         // something needs it
	CodeRangeInUse  Code = "range_in_use"   // of addresses
	CodeOutdated    Code = "outdated"       // someone else changed it since it was read
	// CodeOldConnection is for a confirmation that must come through a new one.
	CodeOldConnection Code = "old_connection"
	CodeNoSpace       Code = "no_space"
	CodeQuota         Code = "quota_exceeded" // of a group
	CodeNoAgent       Code = "guest_agent"    // it does not answer in the VM
	// CodeRightMissing is for a version that reaches out of its containers.
	CodeRightMissing Code = "right_missing"
	CodeInternal     Code = "internal"

	CodeUnauthorized    Code = "unauthorized" // nobody known
	CodeForbidden       Code = "forbidden"    // the role does not allow it
	CodeCodeRequired    Code = "code_required"
	CodeTooManyAttempts Code = "too_many_attempts"
	CodeWeakPassword    Code = "weak_password"
	CodeLastAdmin       Code = "last_admin"
	CodeTOTPRequired    Code = "totp_required" // the account has no double authentication
	CodeLocalOnly       Code = "local_only"    // not by the domain that is open to the Internet

	CodeApprovalRequired Code = "approval_required" // an AI agent waits for a person
	CodeApprovalClosed   Code = "approval_closed"   // what it asked for has its answer
)

// Error is a failure the user can understand and act upon.
type Error struct {
	Code    Code              `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

func (e *Error) Error() string { return e.Message }

// Errorf builds an Error.
func Errorf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// CodeOf returns the code carried by err, or CodeInternal.
func CodeOf(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return CodeInternal
}
