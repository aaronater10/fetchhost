package main

import (
	"testing"

	"fetchhost/build/signkit"
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/installman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

type key struct {
	pub  string
	priv pkgman.Crypto_ed25519_PrivateKey
}

func newKey(t *testing.T) key {
	t.Helper()
	pub, priv, err := pkgman.Crypto_ed25519_GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return key{signkit.Encode(pub), priv}
}

// scripts stands in for the go command: each build is a small script that
// reports its version.
type scripts struct{ buildErr, checkErr, licenseErr error }

func (s scripts) Build(version string, _ target, path string) error {
	if s.buildErr != nil {
		return s.buildErr
	}
	return pkgman.OS_WriteFile(path, []byte("#!/bin/sh\necho 'fetchhost: "+version+"'\n"), 0o755)
}
func (s scripts) Check(string, string) error { return s.checkErr }
func (s scripts) Licenses(t target) (string, error) {
	return "licenses for " + t.goos + "-" + t.goarch + "\n", s.licenseErr
}

func join(parts ...string) string { return pkgman.Path_filepath_Join(parts...) }

var quiet = &pkgman.Strings_Builder{}

// built makes an unsigned release in <releases>/v<version>.
func built(t *testing.T, version string) (releases, dir string) {
	t.Helper()
	t.Chdir("../..") // build reads LICENSE and build/breaking.json
	releases = t.TempDir()
	dir = join(releases, "v"+version)
	if err := build(version, dir, scripts{}, quiet); err != nil {
		t.Fatal(err)
	}
	return releases, dir
}

func TestCheck(t *testing.T) {
	real := []string{newKey(t).pub}
	for tag, want := range map[string]string{
		"v0.1.0":       "version=0.1.0\nprerelease=false\nbranch=main\nolder=false\nnewest=\nafter=\nbefore=\n",
		"v0.1.0-dev.1": "version=0.1.0-dev.1\nprerelease=true\nbranch=main\nolder=false\nnewest=\nafter=\nbefore=\n",
	} {
		var out pkgman.Strings_Builder
		if err := check(tag, nil, real, real, &out); err != nil || out.String() != want {
			t.Errorf("%s: %q %v", tag, out.String(), err)
		}
	}
	for _, tag := range []string{"", "0.1.0", "v1", "v0.1", "v0.1.0+x", "v01.0.0", "v0.1.0 x", "v0.1.0\nx=y"} {
		if check(tag, nil, real, real, quiet) == nil {
			t.Errorf("%q accepted", tag)
		}
	}
	test := []string{"z88msmtVzNWhOzPGSOFNyd1h57G4qeGeGeWbPwWwq0E="}
	if check("v0.1.0", nil, test, real, quiet) == nil || check("v0.1.0", nil, real, append(real, test...), quiet) == nil {
		t.Error("a test key passed")
	}
}

// The keys built into the app are real ones, not test keys.
func TestBuiltInKeys(t *testing.T) {
	if err := checkKeys(tools.AppPublicKeys, tools.DBPublicKeys); err != nil {
		t.Error(err)
	}
}

// The whole way: build, sign, then install with the app's own code.
func TestSignedReleaseInstalls(t *testing.T) {
	if _, err := pkgman.OS_Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	k := newKey(t)
	releases, dir := built(t, "0.2.0")
	if err := sign("0.2.0", dir, k.priv, []string{k.pub}, quiet); err != nil {
		t.Fatal(err)
	}
	install := func(pub string, goos, goarch string) *models.AppError {
		m := &installman.Manager{Root: t.TempDir(), Running: "0.1.0", Source: installman.LocalReleases{Dir: releases},
			Keys: []string{pub}, GOOS: goos, GOARCH: goarch, MaxDownload: 1 << 20}
		return m.Install(pkgman.Context_Background(), "0.2.0")
	}
	for _, tg := range targets {
		if err := install(k.pub, tg.goos, tg.goarch); err != nil {
			t.Errorf("%v: %v %v", tg, err, err.Args)
		}
	}
	if err := install(newKey(t).pub, "linux", "amd64"); err == nil || err.ID != "installman.signature_bad" {
		t.Errorf("another key: %v", err)
	}
	// One changed byte in each file is refused.
	for name, id := range map[string]string{
		models.AppArchiveName("0.2.0", "linux", "amd64"): "installman.hash_mismatch",
		models.AppBreakingFile:                           "installman.hash_mismatch",
		models.AppSumsFile:                               "installman.signature_bad",
		models.AppSumsSigFile:                            "installman.signature_bad",
	} {
		good, _ := pkgman.OS_ReadFile(join(dir, name))
		bad := append([]byte(nil), good...)
		bad[len(bad)/2] ^= 1
		pkgman.OS_WriteFile(join(dir, name), bad, 0o644)
		if err := install(k.pub, "linux", "amd64"); err == nil || err.ID != id {
			t.Errorf("%s changed: %v", name, err)
		}
		if verify(dir, []string{k.pub}) == nil {
			t.Errorf("%s changed: verify passed", name)
		}
		pkgman.OS_WriteFile(join(dir, name), good, 0o644)
	}
	if err := verify(dir, []string{k.pub}); err != nil {
		t.Error(err)
	}
}

func TestSignRefuses(t *testing.T) {
	k := newKey(t)
	const v = "0.2.0"
	linux := models.AppArchiveName(v, "linux", "amd64")
	_, dir := built(t, v)
	signed := func() error { return sign(v, dir, k.priv, []string{k.pub}, quiet) }
	unsigned := func(when string) {
		for _, name := range []string{models.AppSumsFile, models.AppSumsSigFile} {
			if _, err := pkgman.OS_Lstat(join(dir, name)); err == nil {
				t.Errorf("%s: %s was written", when, name)
			}
		}
	}
	if err := sign(v, dir, k.priv, []string{newKey(t).pub}, quiet); err == nil {
		t.Error("signed with a key the app does not trust")
	}
	unsigned("other key")
	for _, version := range []string{"v0.2.0", "0.3.0", ""} {
		if sign(version, dir, k.priv, []string{k.pub}, quiet) == nil {
			t.Errorf("version %q", version)
		}
	}
	license, _ := archive([]byte("app"), []byte("license"))
	swaps := map[string]map[string][]byte{
		"extra file":     {"notes.txt": []byte("x")},
		"bad archive":    {linux: []byte("not an archive")},
		"bad breaking":   {models.AppBreakingFile: []byte(`{"breaking": false}`)},
		"signed already": {models.AppSumsFile: license},
	}
	for when, files := range swaps {
		for name, data := range files {
			old, rerr := pkgman.OS_ReadFile(join(dir, name))
			pkgman.OS_WriteFile(join(dir, name), data, 0o644)
			if signed() == nil {
				t.Errorf("%s signed", when)
			}
			pkgman.OS_Remove(join(dir, name))
			if rerr == nil {
				if signed() == nil {
					t.Errorf("%s missing: signed", name)
				}
				pkgman.OS_WriteFile(join(dir, name), old, 0o644)
			}
		}
		unsigned(when)
	}
	if err := signed(); err != nil {
		t.Errorf("restored: %v", err)
	}
	if _, err := releaseFiles(v, join(dir, "none")); err == nil {
		t.Error("missing folder")
	}
}

func TestBuildFails(t *testing.T) {
	t.Chdir("../..")
	boom := pkgman.Errors_New("boom")
	for name, b := range map[string]scripts{"build": {buildErr: boom}, "check": {checkErr: boom}, "licenses": {licenseErr: boom}} {
		if err := build("0.2.0", join(t.TempDir(), "d"), b, quiet); err == nil || err.Error() != "boom" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if build("v0.2.0", join(t.TempDir(), "d"), scripts{}, quiet) == nil {
		t.Error("bad version")
	}
	if build("0.2.0", t.TempDir(), scripts{}, quiet) == nil {
		t.Error("used a folder that was there")
	}
	t.Chdir(t.TempDir())
	if build("0.2.0", "d", scripts{}, quiet) == nil {
		t.Error("built outside the project")
	}
}

// Builds the real app for this machine only, with both stamps.
func TestGoBuild(t *testing.T) {
	t.Chdir("../..")
	path := join(t.TempDir(), "app")
	if err := (goBuild{}).Build("0.3.0-dev.2", target{pkgman.Runtime_GOOS, pkgman.Runtime_GOARCH}, path); err != nil {
		t.Fatal(err)
	}
	if err := (goBuild{}).Check("0.3.0-dev.2", path); err != nil {
		t.Error(err)
	}
	if (goBuild{}).Check("0.3.0", path) == nil {
		t.Error("the wrong version passed")
	}
	// A program without the release stamp is refused.
	pkgman.OS_WriteFile(path+"2", []byte("#!/bin/sh\necho 'fetchhost: 0.3.0'\n"), 0o755)
	if err := (goBuild{}).Check("0.3.0", path+"2"); err == nil || !pkgman.Strings_Contains(err.Error(), "stamp") {
		t.Errorf("no stamp: %v", err)
	}
	if (goBuild{}).Build("0.3.0", target{"linux", "nope"}, path) == nil {
		t.Error("an unknown target built")
	}
}

func TestRun(t *testing.T) {
	t.Setenv(keyEnv, "")
	for _, args := range [][]string{nil, {"check"}, {"check", "0.1.0"}, {"check", "v0.1.0", "/none"}, {"check", "0.1.0", "LICENSE"}, {"nope", "x"}, {"sign", "0.1.0"},
		{"sign", "0.1.0", t.TempDir()}, {"build", "x", "y"}} {
		if run(args, quiet) == nil {
			t.Errorf("%v accepted", args)
		}
	}
}
