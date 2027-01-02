package instance

import "path"

// Power is a way for a container to control its node.
type Power string

// The ways to control a node.
const (
	Privileged  Power = "privileged"
	HoldsDocker Power = "docker" // the socket that gives orders to Docker
)

// OpensDocker says whether a path of the node leads to the socket of Docker.
func OpensDocker(source string) bool {
	if !path.IsAbs(source) {
		return false
	}
	switch source = path.Clean(source); source {
	case "/", "/var", "/var/run", "/run":
		return true
	}
	return path.Base(source) == "docker.sock"
}
