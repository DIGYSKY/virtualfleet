// Package compose reads the files of Docker Compose that come from a repository,
// and says what VirtualFleet has to make of them (ADR-0027). It runs nothing. The files
// come from someone who may have no right on the node: they are read from the
// repository only, and what VirtualFleet does not know how to do is refused.
package compose

import (
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	maxFile = 512 << 10 // bytes, of one text to read
	// MaxServices bounds what one file can make.
	MaxServices = 50
)

// Right is something that reaches out of the containers, and that a file only has
// when an administrator grants it to the project.
type Right string

// The rights.
const (
	Privileged   Right = "privileged"
	HostPaths    Right = "host_paths"
	DockerSocket Right = "docker_socket"
	HostNetwork  Right = "host_network"
	Devices      Right = "devices"
	Capabilities Right = "capabilities"
	// NodePorts publishes the ports of the file on the node. Without it, they stay
	// inside, and nothing is refused.
	NodePorts Right = "node_ports"
)

// Rights lists them all.
var Rights = []Right{Privileged, HostPaths, DockerSocket, HostNetwork, Devices, Capabilities, NodePorts}

// Need is what a service asks for.
type Need struct {
	Right   Right  `json:"right"`
	Service string `json:"service"`
	What    string `json:"what"` // such as /dev/ttyUSB0
}

// NoteCode is something worth knowing about a file.
type NoteCode string

// The notes.
const (
	NoteIgnored    NoteCode = "ignored"      // What is the option
	NoteReadOnly   NoteCode = "read_only"    // What is a path of the repository
	NoteVolume     NoteCode = "volume"       // What is a path that the repository does not have
	NoteOneNetwork NoteCode = "one_network"  // What lists the networks
	NoteUnpublish  NoteCode = "unpublished"  // What is the port of the node
	NoteSkipped    NoteCode = "skipped"      // by its profile
	NoteVolumeName NoteCode = "volume_named" // What is the name that the volume does not get
)

// Note is something that VirtualFleet does in its own way.
type Note struct {
	Code    NoteCode `json:"code"`
	Service string   `json:"service,omitempty"`
	What    string   `json:"what,omitempty"`
}

func (n Note) String() string {
	where := ""
	if n.Service != "" {
		where = n.Service + ": "
	}
	switch n.Code {
	case NoteIgnored:
		return where + n.What + " is ignored"
	case NoteReadOnly:
		return where + n.What + " comes from the repository: the container can only read it"
	case NoteVolume:
		return where + n.What + " is not in the repository: a volume takes its place, and stays from one version to the next"
	case NoteOneNetwork:
		return "the networks " + n.What + " become a single one, for the app only"
	case NoteUnpublish:
		return where + "the port " + n.What + " is not published on the node: the project does not have this right"
	case NoteSkipped:
		return where + "not deployed, because of its profile"
	case NoteVolumeName:
		return "the volume does not get the name " + n.What + ", but one of the app"
	default:
		return where + n.What
	}
}

// Kind is what a path of the repository leads to.
type Kind string

// The kinds. A path that leads to nothing has None.
const (
	None      Kind = "none"
	File      Kind = "file"
	Directory Kind = "directory"
)

// Bundle is what it takes to read a file again without its repository. It may hold
// secrets that someone committed.
type Bundle struct {
	File  string            `json:"file"` // from the root of the repository
	Text  string            `json:"text"`
	Env   map[string]string `json:"env,omitempty"`   // the texts of the env files, by path
	Paths map[string]Kind   `json:"paths,omitempty"` // what the services mount
}

// Options is what changes how a file is read.
type Options struct {
	App     string
	Network string // that the services share, named after the app when empty
	Number  int    // of the version
	// Values are the variables of the app. They win over the .env of the repository.
	Values map[string]string
	Grants []Right
	// Draft reads a file before the variables are known: the missing ones are empty.
	Draft bool
}

// Variable is one that a file uses.
type Variable struct {
	Name     string `json:"name"`
	Default  string `json:"default,omitempty"` // of the file, or of the .env of the repository
	Required bool   `json:"required"`          // nothing gives it a value
}

// Content is a file for the containers of a version. It is a path of the
// repository, or a text.
type Content struct {
	Path string // in the volume of the files
	From string // in the repository, when it is not a text
	Text string
	UID  int
	GID  int
	Mode int64 // the one of the repository when 0
}

// Service is a container to make.
type Service struct {
	Name     string // in the file
	Instance string
	Spec     instance.Spec
	Build    *instance.Build // nil when the image comes from a registry
	Fetch    bool            // the image again, even if the node has it
	Rollout  instance.Rollout
	Ports    []uint16 // the ones that it listens to, as far as the file tells
	Files    bool     // it mounts the volume of the files
}

// Plan is what a file asks for.
type Plan struct {
	Services  []Service // each one after those that it needs
	Network   string    // for the app only
	Volume    string    // of the files, empty when there are none
	Contents  []Content
	Notes     []Note
	Needs     []Need
	Variables []Variable
}

// Missing lists the needs that nobody granted and that a version cannot do
// without.
func (p Plan) Missing(grants []Right) []Need {
	return slices.DeleteFunc(slices.Clone(p.Needs), func(n Need) bool { return n.Right == NodePorts || slices.Contains(grants, n.Right) })
}

// RightsOf gives the rights of some needs, each one once.
func RightsOf(needs []Need) []Right {
	var out []Right
	for _, n := range needs {
		if !slices.Contains(out, n.Right) {
			out = append(out, n.Right)
		}
	}
	return out
}

// RefuseMissing explains which rights an administrator would have to grant.
func RefuseMissing(needs []Need) error {
	if len(needs) == 0 {
		return nil
	}
	words := make([]string, len(needs))
	for i, n := range needs {
		words[i] = n.Service + ": " + n.What
	}
	rights := make([]string, 0, len(needs))
	for _, r := range RightsOf(needs) {
		rights = append(rights, string(r))
	}
	err := instance.Errorf(instance.CodeRightMissing, "this version asks for rights that the project does not have: %s", strings.Join(words, ", "))
	err.Details = map[string]string{"rights": strings.Join(rights, ",")}
	return err
}

func invalid(format string, args ...any) error {
	return instance.Errorf(instance.CodeInvalid, format, args...)
}

// BuiltImages is the start of the names of what VirtualFleet builds. No registry has this
// name: nothing ever tries to download them.
const BuiltImages = "localhost/virtualfleet/"

// Version gives the name of the version that a built image or a volume of files
// belongs to, or "".
func Version(name string) string {
	if rest, ok := strings.CutPrefix(name, BuiltImages); ok {
		app, number, found := cutLast(rest, ":")
		if !found {
			return ""
		}
		app, _, _ = strings.Cut(app, "/")
		return BuiltImages + app + ":" + number
	}
	if app, number, found := cutLast(name, filesInfix); found && digits(number) {
		return BuiltImages + app + ":" + number
	}
	return ""
}

func digits(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
}

func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}
