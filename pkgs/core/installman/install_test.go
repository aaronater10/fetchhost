package installman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// installedBase is a manager whose current version 0.1.0 is installed.
func installedBase(t *testing.T, key testKey) (*Manager, string) {
	t.Helper()
	m, rel := newManager(t, key)
	install(t, m, "0.1.0", "0.1.0", "")
	setCurrent(t, m, "0.1.0")
	return m, rel
}

// checkUntouched fails unless the failed install left no trace.
func checkUntouched(t *testing.T, m *Manager, v string) {
	t.Helper()
	if _, err := pkgman.OS_Lstat(m.appDir(v)); err == nil {
		t.Errorf("app/%s exists after a failed install", v)
	}
	if left := entries(t, pkgman.Path_filepath_Join(m.Root, tmpDirName)); len(left) != 0 {
		t.Errorf("tmp/ holds %v", left)
	}
	if got := readLink(t, m); got != "0.1.0" {
		t.Errorf("current moved to %q", got)
	}
	if list, _ := m.Installed(); len(list) != 1 || list[0].Version != "0.1.0" {
		t.Errorf("installed list changed: %+v", list)
	}
	if err := smokeTest(ctx(), m.appDir("0.1.0", binaryName), "0.1.0"); err != nil {
		t.Errorf("the current app no longer runs: %v", err)
	}
}

func TestInstallGood(t *testing.T) {
	needShell(t)
	key := newKey(t)
	m, rel := installedBase(t, key)
	publish(t, rel, key, release{version: "0.2.0", breaking: `{"breaking": true, "note": "new DB format"}`})
	var out pkgman.Bytes_Buffer
	m.Out = &out

	if err := m.Install(ctx(), "0.2.0"); err != nil {
		t.Fatal(err)
	}
	modes := map[string]pkgman.IO_fs_FileMode{binaryName: 0o755, licenseName: 0o644, models.AppBreakingFile: 0o644}
	for name, mode := range modes {
		info, err := pkgman.OS_Lstat(m.appDir("0.2.0", name))
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != mode {
			t.Errorf("%s: %v %v, want a file with mode %o", name, info, err, mode)
		}
	}
	saved, _ := pkgman.OS_ReadFile(m.appDir("0.2.0", models.AppBreakingFile))
	if info, err := models.ParseBreaking(saved); err != nil || !info.Breaking || info.Note != "new DB format" {
		t.Errorf("saved breaking.json %q: %+v %v", saved, info, err)
	}
	if err := smokeTest(ctx(), m.appDir("0.2.0", binaryName), "0.2.0"); err != nil {
		t.Errorf("installed app: %v", err)
	}
	if got := readLink(t, m); got != "0.1.0" {
		t.Errorf("Install moved current to %q", got)
	}
	if left := entries(t, pkgman.Path_filepath_Join(m.Root, tmpDirName)); len(left) != 0 {
		t.Errorf("tmp/ holds %v", left)
	}
	if out.String() != "Downloading fetchhost 0.2.0...\n" {
		t.Errorf("progress %q", out.String())
	}

	// A second install of the same version does nothing.
	marker := m.appDir("0.2.0", "marker")
	pkgman.OS_WriteFile(marker, []byte("x"), 0o644)
	out.Reset()
	if err := m.Install(ctx(), "0.2.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := pkgman.OS_Stat(marker); err != nil || out.Len() != 0 {
		t.Errorf("second install touched the folder or downloaded again (%q)", out.String())
	}
}

func TestInstallPrerelease(t *testing.T) {
	needShell(t)
	key := newKey(t)
	m, rel := installedBase(t, key)
	publish(t, rel, key, release{version: "0.2.0-dev.3"})
	if err := m.Install(ctx(), "0.2.0-dev.3"); err != nil {
		t.Fatal(err)
	}
	if !m.isInstalled("0.2.0-dev.3") {
		t.Error("not installed")
	}
}

func TestInstallRefused(t *testing.T) {
	needShell(t)
	other := newKey(t)
	cases := []struct {
		name  string
		rel   release
		setup func(m *Manager)
		id    string
	}{
		{"bad signature", release{badSig: true}, nil, "installman.signature_bad"},
		{"wrong key", release{signer: &other}, nil, "installman.signature_bad"},
		{"sums changed after signing", release{editSums: true}, nil, "installman.signature_bad"},
		{"no signature", release{noSig: true}, nil, "installman.unsigned"},
		{"archive changed", release{editArch: true}, nil, "installman.hash_mismatch"},
		{"breaking.json changed", release{editBreak: true}, nil, "installman.hash_mismatch"},
		{"no breaking.json", release{noBreak: true}, nil, "installman.release_file_bad"},
		{"bad breaking.json", release{breaking: `{"breaking": true}`}, nil, "installman.release_file_bad"},
		{"archive over the limit", release{}, func(m *Manager) { m.MaxDownload = 50 }, "installman.too_large"},
		{"path outside the folder", release{entries: []tarEntry{{"../fetchhost", appScript("0.2.0"), 0o755}, {licenseName, "l", 0o644}}}, nil, "installman.archive_bad"},
		{"no LICENSE", release{entries: []tarEntry{{binaryName, appScript("0.2.0"), 0o755}}}, nil, "installman.archive_bad"},
		{"no binary", release{entries: []tarEntry{{licenseName, "l", 0o644}}}, nil, "installman.archive_bad"},
		{"extra file", release{entries: []tarEntry{{binaryName, appScript("0.2.0"), 0o755}, {licenseName, "l", 0o644}, {"README", "x", 0o644}}}, nil, "installman.archive_bad"},
		{"wrong version printed", release{reported: "0.3.0"}, nil, "installman.smoke_failed"},
		{"app fails to run", release{script: "#!/bin/sh\nexit 3\n"}, nil, "installman.smoke_failed"},
		{"no build for this platform", release{platform: "darwin_arm64"}, nil, "installman.no_build"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			key := newKey(t)
			m, rel := installedBase(t, key)
			c.rel.version = "0.2.0"
			publish(t, rel, key, c.rel)
			if c.setup != nil {
				c.setup(m)
			}
			wantID(t, m.Install(ctx(), "0.2.0"), c.id)
			checkUntouched(t, m, "0.2.0")
		})
	}
}

func TestInstallHang(t *testing.T) {
	needShell(t)
	key := newKey(t)
	m, rel := installedBase(t, key)
	publish(t, rel, key, release{version: "0.2.0", script: hangScript})
	// The smoke test has its own 15 second limit; a shorter run limit wins.
	c, cancel := pkgman.Context_WithTimeout(ctx(), 2*pkgman.Time_Second)
	defer cancel()
	wantID(t, m.Install(c, "0.2.0"), "installman.smoke_failed")
	checkUntouched(t, m, "0.2.0")
}

func TestInstallNotPublished(t *testing.T) {
	key := newKey(t)
	m, _ := installedBase(t, key)
	wantID(t, m.Install(ctx(), "0.9.0"), "installman.not_found")
	if _, err := pkgman.OS_Lstat(m.appDir("0.9.0")); err == nil {
		t.Error("folder made for a missing version")
	}
}

func TestInstallFolderExists(t *testing.T) {
	needShell(t)
	key := newKey(t)
	m, rel := installedBase(t, key)
	publish(t, rel, key, release{version: "0.2.0"})
	// A folder without a working app is never overwritten.
	pkgman.OS_MkdirAll(m.appDir("0.2.0"), 0o755)
	pkgman.OS_WriteFile(m.appDir("0.2.0", "keep"), []byte("mine"), 0o644)
	wantID(t, m.Install(ctx(), "0.2.0"), "installman.folder_exists")
	if data, err := pkgman.OS_ReadFile(m.appDir("0.2.0", "keep")); err != nil || string(data) != "mine" {
		t.Errorf("the folder was changed: %q %v", data, err)
	}
	if names := entries(t, m.appDir("0.2.0")); len(names) != 1 {
		t.Errorf("folder holds %v", names)
	}
}

func TestInstallCleansOldLeftovers(t *testing.T) {
	needShell(t)
	key := newKey(t)
	m, rel := installedBase(t, key)
	publish(t, rel, key, release{version: "0.2.0"})
	tmp := pkgman.Path_filepath_Join(m.Root, tmpDirName)
	pkgman.OS_MkdirAll(pkgman.Path_filepath_Join(tmp, "dl-old"), 0o700)
	pkgman.OS_MkdirAll(pkgman.Path_filepath_Join(tmp, "dl-new"), 0o700)
	old := pkgman.Time_Now().Add(-2 * pkgman.Time_Hour)
	pkgman.OS_Chtimes(pkgman.Path_filepath_Join(tmp, "dl-old"), old, old)

	if err := m.Install(ctx(), "0.2.0"); err != nil {
		t.Fatal(err)
	}
	// A recent folder may belong to another run, so it stays.
	if got := pkgman.Strings_Join(entries(t, tmp), ","); got != "dl-new" {
		t.Errorf("tmp/ holds %s, want only dl-new", got)
	}
}

func TestSmokeReason(t *testing.T) {
	needShell(t)
	dir := t.TempDir()
	app := pkgman.Path_filepath_Join(dir, binaryName)
	// Only the first line, at most 80 characters, goes into the message.
	writeExe(t, app, "#!/bin/sh\necho "+pkgman.Strings_Repeat("x", 100)+"\necho second line\n")
	e := smokeTest(ctx(), app, "0.2.0")
	wantID(t, e, "installman.smoke_failed")
	if e.Args["reason"] != "it reported \""+pkgman.Strings_Repeat("x", 80)+"\"" || e.Args["version"] != "0.2.0" {
		t.Errorf("reason %q", e.Args["reason"])
	}
	// The app gets only the version check variable. env shows what was
	// passed, less PWD, which the shell sets itself.
	if _, err := pkgman.OS_Stat("/usr/bin/env"); err != nil {
		return
	}
	writeExe(t, app, "#!/bin/sh\necho \"fetchhost: $(/usr/bin/env -u PWD)\"\n")
	if e := smokeTest(ctx(), app, VersionCheckEnv+"=1"); e != nil {
		t.Errorf("the app saw more than the check variable: %v", e.Args)
	}
}
