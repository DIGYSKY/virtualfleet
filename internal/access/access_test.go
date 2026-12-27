package access

import "testing"

func TestRoles(t *testing.T) {
	for i, r := range Roles {
		for j, needed := range Roles {
			if got := r.Allows(needed); got != (i >= j) {
				t.Errorf("%s allows %s: %t", r, needed, got)
			}
			if got := Least(r, needed); got != Roles[min(i, j)] {
				t.Errorf("least of %s and %s: %s", r, needed, got)
			}
		}
	}
	for _, bad := range []Role{"", "root"} {
		if bad.Valid() || bad.Allows(Viewer) || Admin.Allows(bad) || bad.Allows(bad) {
			t.Errorf("the role %q has rights", bad)
		}
		if got := Least(Admin, bad); got.Allows(Viewer) {
			t.Errorf("least of admin and %q: %s", bad, got)
		}
		if got := Least(bad, Admin); got.Allows(Viewer) {
			t.Errorf("least of %q and admin: %s", bad, got)
		}
	}
}
