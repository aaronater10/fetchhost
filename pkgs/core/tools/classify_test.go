package tools_test

import (
	"testing"

	"fetchhost/pkgs/core/tools"
)

func TestClassifyOutput(t *testing.T) {
	match := []string{"No such file", "Permission denied"}
	cases := []struct {
		name     string
		output   string
		errMatch []string
		failed   bool
		reason   string
	}{
		{"no match", "Linux web1 6.8.0\n", match, false, ""},
		{"match", "cat: /x: No such file or directory\n", match, true, "Matched error condition: No such file"},
		{"empty match list", "No such file\n", nil, false, ""},
		{"empty entry skipped", "ok\n", []string{""}, false, ""},
		{"empty output", "", match, true, "No output or Non-existent"},
		{"only whitespace", " \n\t\r\n", match, true, "No output or Non-existent"},
		{"empty with no list", "", nil, true, "No output or Non-existent"},
		{"first entry wins", "Permission denied; No such file", match, true, "Matched error condition: No such file"},
		{"second entry", "Permission denied", match, true, "Matched error condition: Permission denied"},
		{"case-sensitive", "permission denied", match, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			failed, reason := tools.ClassifyOutput(c.output, c.errMatch)
			if failed != c.failed || reason != c.reason {
				t.Errorf("got (%v, %q), want (%v, %q)", failed, reason, c.failed, c.reason)
			}
		})
	}
}
