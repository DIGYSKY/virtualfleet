package core

import (
	"cmp"
	"regexp"
	"strings"
	"unicode"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	maxNameLength = 50 // leaves room for "-replica-<n>" in 63 characters (N-04)
	replicaInfix  = "-replica-"

	defaultVMVCPU   = 1
	defaultVMMemory = 1 << 30
	minVMMemory     = 128 << 20
	defaultVMDisk   = 10 << 30
	minCtrMemory    = 6 << 20 // refused by Docker below
	maxVCPU         = 1024
	maxQuery        = 200
	minPassword     = 8
	maxPassword     = 72 // bcrypt ignores the rest
)

var (
	namePattern = regexp.MustCompile(`^[a-z]([a-z0-9-]*[a-z0-9])?$`)
	userPattern = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	keyPattern  = regexp.MustCompile(`^(ssh-|ecdsa-|sk-)[a-z0-9@.-]+ [A-Za-z0-9+/]+=*( [^\r\n]*)?$`)
)

func invalid(format string, args ...any) error {
	return instance.Errorf(instance.CodeInvalid, format, args...)
}

// checkName applies N-03 and N-04.
func checkName(what, name string) error {
	switch {
	case name == "":
		return invalid("the %s is missing", what)
	case len(name) > maxNameLength:
		return invalid("the %s %q is too long: %d characters at most", what, name, maxNameLength)
	case !namePattern.MatchString(name):
		return invalid("invalid %s %q: use lowercase letters, digits and dashes, start with a letter, do not end with a dash", what, name)
	case strings.Contains(name, replicaInfix):
		return invalid("invalid %s %q: %q is reserved for replicas", what, name, replicaInfix)
	default:
		return nil
	}
}

// normalize checks a request and fills in the defaults, so that the state holds
// exactly what will be created.
func normalize(req CreateRequest) (CreateRequest, error) {
	if req.Group == "" {
		req.Group = instance.DefaultGroup
	}
	if err := checkInstanceName(req.Name); err != nil {
		return req, err
	}
	if err := checkName("group", req.Group); err != nil {
		return req, err
	}
	if req.Kind == instance.VM && strings.Contains(req.Name, "/") {
		// Nothing shows the screen of a VM inside another one, whose QEMU may lack the other cards.
		req.Spec.Video = cmp.Or(req.Spec.Video, "std")
	}
	if s := &req.Spec; s.IP6 == "" && strings.Contains(s.IP, ":") { // where IPv6 addresses went before
		s.IP6, s.IP = s.IP, ""
		s.Gateway6, s.Gateway = s.Gateway, ""
	}
	if len(req.Spec.Open) > 0 && req.Spec.Firewall == nil {
		req.Spec.Firewall = new(true)
	}
	fillNew(req.Kind, &req.Spec)
	fillInside(req.Kind, req.Name, &req.Spec)
	if req.Password != "" && req.Kind != instance.VM {
		return req, invalid("a password only applies to a VM")
	}
	if err := checkPassword(req.Password); err != nil {
		return req, err
	}
	return req, checkSpec(req.Kind, &req.Spec)
}

// checkPassword never repeats the password in its answer.
func checkPassword(password string) error {
	if password == "" {
		return nil
	}
	if len(password) < minPassword || len(password) > maxPassword {
		return invalid("the password must have between %d and %d bytes", minPassword, maxPassword)
	}
	if strings.ContainsFunc(password, unicode.IsControl) {
		return invalid("the password cannot hold a control character, such as a line break")
	}
	return nil
}
