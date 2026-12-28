package main

import (
	"testing"

	"fetchhost/pkgs"
)

// tools has 8 of 10 statements covered, dbman 5 of 10: 65% overall.
const profile = `mode: set
fetchhost/pkgs/core/tools/a.go:1.1,2.2 8 1
fetchhost/pkgs/core/tools/a.go:3.1,4.2 2 0
fetchhost/pkgs/core/dbman/b.go:1.1,2.2 5 0
fetchhost/pkgs/core/dbman/b.go:1.1,2.2 5 3
fetchhost/pkgs/core/dbman/b.go:3.1,4.2 5 0
`

func TestCompare(t *testing.T) {
	quiet := &pkgman.Strings_Builder{}
	for floors, ok := range map[string]bool{
		"overall 65": true,
		"# note\noverall 65 # why\n\npkgs/core/tools 80\npkgs/core/dbman 50\n": true,
		"overall 66":                     false,
		"overall 65\npkgs/core/tools 81": false,
		"overall 65\npkgs/core/gone 0":   false,
		"pkgs/core/tools 80":             false,
		"overall":                        false,
		"overall x":                      false,
		"overall 101":                    false,
		"overall 10\noverall 10":         false,
		"overall 6 5":                    false,
		"":                               false,
	} {
		if err := compare(profile, floors, quiet); (err == nil) != ok {
			t.Errorf("%q: %v", floors, err)
		}
	}
	for _, bad := range []string{"", "x", "mode: set\nbad", "mode: set\na/b.go:1 x 1", "mode: set\nb.go:1 1 1", "mode: set"} {
		if compare(bad, "overall 0", quiet) == nil {
			t.Errorf("profile %q accepted", bad)
		}
	}
	var out pkgman.Strings_Builder
	compare(profile, "overall 65\npkgs/core/dbman 51", &out)
	if !pkgman.Strings_Contains(out.String(), "BELOW") || !pkgman.Strings_Contains(out.String(), "65.0%") {
		t.Error(out.String())
	}
}

func TestRun(t *testing.T) {
	quiet := &pkgman.Strings_Builder{}
	dir := t.TempDir()
	p, f := pkgman.Path_filepath_Join(dir, "p"), pkgman.Path_filepath_Join(dir, "f")
	if run(nil, quiet) == nil || run([]string{p, f}, quiet) == nil {
		t.Error("missing files accepted")
	}
	pkgman.OS_WriteFile(p, []byte(profile), 0o644)
	if run([]string{p, f}, quiet) == nil {
		t.Error("missing floors accepted")
	}
	pkgman.OS_WriteFile(f, []byte("overall 65\n"), 0o644)
	if err := run([]string{p, f}, quiet); err != nil {
		t.Error(err)
	}
	// The real floors file has every package with a floor.
	data, err := pkgman.OS_ReadFile("../coverage-floors.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"overall", "tools", "installman", "gitman", "userman", "argman", "dbman"} {
		if !pkgman.Strings_Contains(string(data), name) {
			t.Errorf("no floor for %s", name)
		}
	}
}
