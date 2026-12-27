package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/core"
)

func TestADomainWithoutAddressIsAnEmptyList(t *testing.T) {
	out, err := json.Marshal(toEntrypoint(core.Entrypoint{Reach: &core.Reach{State: core.ReachNowhere}}))
	if err != nil || !strings.Contains(string(out), `"addresses":[]`) {
		t.Errorf("reach = %s %v", out, err)
	}
}
