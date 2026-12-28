package main

import (
	"testing"

	"fetchhost/pkgs"
)

func TestNextStep(t *testing.T) {
	cases := []struct{ published, allowed, refused string }{
		{"", "0.1.0 0.1.0-dev.1", "0.0.1 0.1.1 0.2.0 1.0.0 0.1.0-dev.2 0.1.0-dev.0"},
		{"v0.1.0-dev.1 v0.1.0-dev.2", "0.1.0 0.1.0-dev.3", "0.1.0-dev.1 0.1.0-dev.2 0.1.0-dev.4 0.1.1 0.2.0-dev.1"},
		{"v0.1.5", "0.1.6 0.2.0 1.0.0 0.1.6-dev.1 0.2.0-dev.1 1.0.0-dev.1",
			"0.1.7 0.3.0 2.0.0 0.2.1 0.2.5 1.1.0 1.0.1 0.1.5 0.1.4 0.0.9 0.1.5-dev.1 0.1.6-dev.2 0.1.6-dve.1 0.1.6-dev 0.1.6-dev.1.2 0.1.6-dev.x"},
		{"v0.1.9", "0.1.10", "0.1.11"},
		// Older lines, in any order, among tags that are not versions.
		{"v0.2.0 nightly v0.1.6 v1.0.0 v0.1.5 0.9.0 v0.1.7-dev.1 v0.1.7-rc.1", "0.1.7 0.1.7-dev.2 0.2.1 1.0.1 1.1.0 2.0.0",
			"0.1.8 0.1.6 0.1.4 0.2.2 0.3.0 0.0.1 1.0.0 1.2.0 0.1.7-dev.1 0.1.7-dev.3"},
		{"v99999999999999999999.0.0", "0.1.0", "99999999999999999999.0.1"},
	}
	for _, c := range cases {
		tags := pkgman.Strings_Fields(c.published)
		for _, v := range pkgman.Strings_Fields(c.allowed) {
			if _, err := nextStep(v, tags); err != nil {
				t.Errorf("after %q: %s refused: %v", c.published, v, err)
			}
		}
		for _, v := range pkgman.Strings_Fields(c.refused) {
			if s, err := nextStep(v, tags); err == nil {
				t.Errorf("after %q: %s allowed: %+v", c.published, v, s)
			}
		}
	}
}

func TestStepBranch(t *testing.T) {
	tags := []string{"v0.1.5", "v0.1.6", "v0.2.0", "v0.2.1", "v0.3.0"}
	for v, want := range map[string]step{
		"0.3.1":       {branch: "main", newest: "0.3.0"},
		"1.0.0-dev.1": {branch: "main", newest: "0.3.0"},
		"0.1.7":       {"release-0.1", true, "0.3.0", "0.1.6", "0.2.0"},
		"0.2.2-dev.1": {"release-0.2", true, "0.3.0", "0.2.1", "0.3.0"},
	} {
		if got, err := nextStep(v, tags); err != nil || got != want {
			t.Errorf("%s: %+v %v", v, got, err)
		}
	}
}
