package models

import "testing"

func TestCheckCompatVersions(t *testing.T) {
	r := SchemaRange{Min: 1, Max: 1}
	for _, c := range []struct {
		app, min string
		ok       bool
	}{
		{"0.1.0", "0.1.0", true}, {"0.1.1", "0.1.0", true}, {"0.1.0", "0.1.1", false},
		// A pre-release counts as the version it leads up to.
		{"0.1.0-dev.1", "0.1.0", true}, {"0.2.0-dev.3", "0.2.0", true}, {"0.2.0-dev.1", "0.1.0", true},
		{"0.1.0-dev.1", "0.1.1", false}, {"0.1.0-dev.9", "0.2.0", false}, {"0.1.0-dev.1", "1.0.0", false},
		// A DB that asks for a pre-release is compared in full.
		{"0.2.0-dev.1", "0.2.0-dev.2", false}, {"0.2.0-dev.2", "0.2.0-dev.2", true}, {"0.2.0", "0.2.0-dev.2", true},
		{DevAppVersion, "9.0.0", true}, {"", "0.1.0", false}, {"x", "0.1.0", false},
	} {
		ok, tooNew, tooOld, needed := CheckCompat(DBHeader{Schema: 1, MinAppVersion: c.min}, c.app, r)
		if ok != c.ok || tooNew == ok || tooOld || !ok && needed != c.min {
			t.Errorf("app %q, DB needs %s: ok %v tooNew %v tooOld %v needed %q", c.app, c.min, ok, tooNew, tooOld, needed)
		}
	}
	// The schema is checked for a pre-release too.
	if ok, tooNew, _, _ := CheckCompat(DBHeader{Schema: 2, MinAppVersion: "0.1.0"}, "0.1.0-dev.1", r); ok || !tooNew {
		t.Error("a newer schema passed")
	}
}
