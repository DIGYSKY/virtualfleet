package instance

import "strings"

// DockerHub is the registry of the images whose name gives none.
const DockerHub = "docker.io"

// RegistryAccount opens a registry of images.
type RegistryAccount struct {
	Host     string `json:"host"` // with its port, if it has one
	Username string `json:"username"`
	Password string `json:"password"` // or a token
}

// RegistryOf returns the registry that an image comes from.
func RegistryOf(image string) string {
	host, _, found := strings.Cut(image, "/")
	if !found || !strings.ContainsAny(host, ".:") && host != "localhost" {
		return DockerHub
	}
	return strings.ToLower(host)
}
