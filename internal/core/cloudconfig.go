package core

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// reservedInCloudConfig are the keys that VirtualFleet writes: the other settings are
// the way to change them.
var reservedInCloudConfig = []string{"hostname", "users", "ssh_authorized_keys", "password", "chpasswd", "ssh_pwauth", "timezone", "packages"}

// checkCloudConfig refuses what cloud-init would only complain about in the logs
// of the VM.
func checkCloudConfig(text string) error {
	if text == "" {
		return nil
	}
	if len(text) > maxCloudConfig {
		return invalid("the cloud-init configuration is too long: 64 KiB at most")
	}
	if !strings.HasPrefix(text, "#cloud-config") {
		return invalid("the cloud-init configuration must start with #cloud-config")
	}
	var config map[string]any
	if err := yaml.Unmarshal([]byte(text), &config); err != nil {
		return invalid("the cloud-init configuration is not valid: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if len(config) == 0 {
		return invalid("the cloud-init configuration is empty")
	}
	for _, key := range reservedInCloudConfig {
		if _, found := config[key]; found {
			return invalid("the cloud-init configuration cannot hold %q: VirtualFleet writes it from the other settings", key)
		}
	}
	return nil
}
