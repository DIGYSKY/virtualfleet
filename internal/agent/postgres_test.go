package agent

import (
	"maps"
	"testing"
)

func TestReadConnections(t *testing.T) {
	got, err := readConnections("max 100\n 1\n172.18.0.3 12\nfd00::3 4\n")
	if err != nil || got.Limit != 100 || got.Used != 17 || !maps.Equal(got.From, map[string]int{"": 1, "172.18.0.3": 12, "fd00::3": 4}) {
		t.Errorf("connections = %+v %v", got, err)
	}
	for _, bad := range []string{"", "172.18.0.3 12\n", "max many\n", "psql: error"} {
		if got, err := readConnections(bad); err == nil {
			t.Errorf("%q gives %+v", bad, got)
		}
	}
}
