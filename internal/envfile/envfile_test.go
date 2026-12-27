package envfile

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// The cases are the ones of the web interface: both must read the same thing.
func TestParse(t *testing.T) {
	data, err := os.ReadFile("../../web/src/app/envText.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		What     string
		Text     string
		Entries  [][2]string
		Problems [][2]any
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		entries, problems := Parse(c.Text)
		got, wrong := [][2]string{}, [][2]any(nil)
		for _, e := range entries {
			got = append(got, [2]string{e.Name, e.Value})
		}
		for _, p := range problems {
			wrong = append(wrong, [2]any{float64(p.Line), p.Kind})
		}
		if !reflect.DeepEqual(got, c.Entries) || !reflect.DeepEqual(wrong, c.Problems) {
			t.Errorf("%s:\ngot  %q %v\nwant %q %v", c.What, got, wrong, c.Entries, c.Problems)
		}
	}
}
