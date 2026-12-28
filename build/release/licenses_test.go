package main

import (
	"testing"

	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// Each archive's LICENSE has the project's own license first, then the others.
func TestArchiveLicense(t *testing.T) {
	_, dir := built(t, "0.2.0")
	own, err := pkgman.OS_ReadFile(licenseName)
	if err != nil {
		t.Fatal(err)
	}
	for _, tg := range targets {
		out := t.TempDir()
		rules := tools.ExtractRules{MaxBytes: maxUnpacked,
			Files: map[string]pkgman.IO_fs_FileMode{binaryName: 0o755, licenseName: 0o644}}
		if err := tools.ExtractTarGz(join(dir, models.AppArchiveName("0.2.0", tg.goos, tg.goarch)), out, rules); err != nil {
			t.Fatal(err)
		}
		got, _ := pkgman.OS_ReadFile(join(out, licenseName))
		if string(got) != string(own)+"\nlicenses for "+tg.goos+"-"+tg.goarch+"\n" {
			t.Errorf("%v: %q", tg, got)
		}
	}
}

// Every module built into the app has its license text in the list. This fails
// when a new module comes without one.
func TestRealLicenses(t *testing.T) {
	t.Chdir("../..")
	for _, tg := range targets {
		text, err := goBuild{}.Licenses(tg)
		if err != nil {
			t.Fatalf("%v: %v", tg, err)
		}
		for _, want := range []string{
			"\nGo standard library", "\ngithub.com/go-git/go-git/v5 v", "\ngolang.org/x/crypto v", "\ngo.yaml.in/yaml/v3 v",
			"The Go Authors", "Apache License", "Canonical Ltd", // the last is in a NOTICE file
		} {
			if !pkgman.Strings_Contains(text, want) {
				t.Errorf("%v: no %q", tg, want)
			}
		}
		if pkgman.Strings_Contains(text, "/pkg/mod/") {
			t.Errorf("%v: has a local path", tg)
		}
	}
}

func TestLicenseTexts(t *testing.T) {
	root := t.TempDir()
	write := func(name string) {
		path := join(root, name)
		pkgman.OS_MkdirAll(pkgman.Path_filepath_Dir(path), 0o755)
		pkgman.OS_WriteFile(path, []byte("text of "+name+"\n"), 0o644)
	}
	for _, name := range []string{"LICENSE.txt", "NOTICE", "license.go", "main.go", "a/b/COPYING", "unused/LICENSE"} {
		write(name)
	}
	// The module's folder and the folders down to a used package count.
	text, err := licenseTexts("example.test/m v1.0.0", root, []string{join(root, "a", "b"), root})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"example.test/m v1.0.0", "text of LICENSE.txt", "text of NOTICE", "text of a/b/COPYING"} {
		if pkgman.Strings_Count(text, want) != 1 {
			t.Errorf("%q is not there once: %q", want, text)
		}
	}
	for _, bad := range []string{"license.go", "main.go", "unused"} {
		if pkgman.Strings_Contains(text, bad) {
			t.Errorf("has %q: %q", bad, text)
		}
	}
	// A notice alone is not a license.
	pkgman.OS_Remove(join(root, "LICENSE.txt"))
	if _, err := licenseTexts("example.test/m v1.0.0", root, []string{root}); err == nil || !pkgman.Strings_Contains(err.Error(), "example.test/m") {
		t.Errorf("no license: %v", err)
	}
}
