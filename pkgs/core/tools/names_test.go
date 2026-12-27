package tools_test

import (
	"testing"

	"fetchhost/pkgs/core/tools"
)

func TestTitleCase(t *testing.T) {
	cases := map[string]string{
		"custom_tools": "Custom_Tools",
		"network":      "Network",
		"NETWORK":      "Network",
		"mIxEd cAsE":   "Mixed Case",
		"os-linux":     "Os-Linux",
		"a_b-c d":      "A_B-C D",
		"":             "",
		"a":            "A",
		"Z":            "Z",
		"__x":          "__X",
	}
	for in, want := range cases {
		if got := tools.TitleCase(in); got != want {
			t.Errorf("TitleCase(%q) = %q, want %q", in, got, want)
		}
	}
}
