package installman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

func TestVersionRules(t *testing.T) {
	norm := map[string]string{"v1.2.3": "1.2.3", "1.2.3": "1.2.3", " v0.1.0-dev.2 ": "0.1.0-dev.2", "vv1.0.0": "v1.0.0", "": ""}
	for in, want := range norm {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}

	valid := map[string]bool{
		"0.1.0": true, "1.2.3": true, "10.20.30": true, "0.1.0-dev.1": true, "0.1.0-dev.10": true, "0.2.0-rc.1": true,
		"": false, "v0.1.0": false, "1.2": false, "1": false, "1.2.3+build": false, "01.2.3": false,
		"1.2.3-": false, "junk": false, "1.2.3 ": false, "../1.2.3": false, "1.2.3/x": false,
	}
	for in, want := range valid {
		if got := validVersion(in); got != want {
			t.Errorf("validVersion(%q) = %v, want %v", in, got, want)
		}
	}

	order := [][2]string{ // lower, higher
		{"0.1.0-dev.2", "0.1.0"},
		{"0.1.0-dev.2", "0.1.0-dev.10"},
		{"0.1.0-dev.9", "0.1.0-rc.1"},
		{"0.9.0", "0.10.0"},
		{"0.1.0", "0.1.1"},
		{"0.1.0", "1.0.0"},
	}
	for _, p := range order {
		if compare(p[0], p[1]) >= 0 || compare(p[1], p[0]) <= 0 {
			t.Errorf("%s should sort below %s", p[0], p[1])
		}
	}
	if compare("0.2.0", "0.2.0") != 0 {
		t.Error("equal versions should compare 0")
	}

	stable := map[string]bool{"0.1.0": true, "1.0.0": true, "0.1.0-dev.1": false, "0.2.0-rc.1": false, "1.0.0-x": false}
	for in, want := range stable {
		if got := isStable(in); got != want {
			t.Errorf("isStable(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestDevRunRefused(t *testing.T) {
	m := &Manager{Running: "0.1.0", Source: LocalReleases{Dir: t.TempDir()}}
	if err := m.Ready(); err == nil || err.ID != "installman.not_installed" {
		t.Errorf("Ready: %v", err)
	}
	_, err := m.Installed()
	wantID(t, err, "installman.not_installed")
	wantID(t, m.Activate(ctx(), "0.1.0"), "installman.not_installed")
	wantID(t, m.Install(ctx(), "0.2.0"), "installman.not_installed")
	_, err = m.Prunable("0.2.0", 2)
	wantID(t, err, "installman.not_installed")
	wantID(t, m.CanRemove("0.0.9"), "installman.not_installed")
	wantID(t, m.Remove("0.0.9"), "installman.not_installed")
	_, err = m.Newest(ctx())
	wantID(t, err, "installman.not_installed")
	_, err = m.Previous(ctx())
	wantID(t, err, "installman.not_installed")
	_, err = m.Find(ctx(), "0.2.0")
	wantID(t, err, "installman.not_installed")
	_, err = m.List(ctx())
	wantID(t, err, "installman.not_installed")
	if got := m.Current(); got != "0.1.0" {
		t.Errorf("Current in a dev run = %q, want the running version", got)
	}
}

func TestCurrent(t *testing.T) {
	m, _ := newManager(t, newKey(t))
	if got := m.Current(); got != "0.1.0" {
		t.Errorf("no link: %q", got)
	}
	install(t, m, "0.2.0", "0.2.0", "")
	setCurrent(t, m, "0.2.0")
	if got := m.Current(); got != "0.2.0" {
		t.Errorf("link: %q", got)
	}
	setCurrent(t, m, "../elsewhere")
	if got := m.Current(); got != "0.1.0" {
		t.Errorf("odd link: %q, want the running version", got)
	}
}

func TestInstalled(t *testing.T) {
	needShell(t)
	m, _ := newManager(t, newKey(t))
	if list, err := m.Installed(); err != nil || list != nil {
		t.Fatalf("no app folder: %v %v", list, err)
	}
	for _, v := range []string{"0.1.0", "0.2.0", "0.10.0", "0.1.0-dev.3"} {
		install(t, m, v, v, "")
	}
	pkgman.OS_MkdirAll(m.appDir("0.3.0"), 0o755) // no binary
	pkgman.OS_MkdirAll(m.appDir("junk"), 0o755)
	pkgman.OS_WriteFile(m.appDir("0.4.0"), []byte("x"), 0o644) // a file, not a folder
	pkgman.OS_MkdirAll(m.appDir("0.5.0", binaryName), 0o755)   // the binary is a folder
	setCurrent(t, m, "0.2.0")

	list, err := m.Installed()
	if err != nil {
		t.Fatal(err)
	}
	want := []Installed{
		{Version: "0.10.0"},
		{Version: "0.2.0", Current: true},
		{Version: "0.1.0", Running: true},
		{Version: "0.1.0-dev.3"},
	}
	if len(list) != len(want) {
		t.Fatalf("got %+v", list)
	}
	for i := range want {
		if list[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, list[i], want[i])
		}
	}
}

func TestActivate(t *testing.T) {
	needShell(t)
	m, _ := newManager(t, newKey(t))
	install(t, m, "0.1.0", "0.1.0", "")
	install(t, m, "0.2.0", "0.2.0", "")
	install(t, m, "0.3.0", "9.9.9", "") // reports the wrong version
	setCurrent(t, m, "0.1.0")

	if err := m.Activate(ctx(), "0.2.0"); err != nil {
		t.Fatal(err)
	}
	if got := readLink(t, m); got != "0.2.0" {
		t.Errorf("link target %q, want the relative 0.2.0", got)
	}
	data, err := pkgman.OS_ReadFile(m.appDir(currentName, licenseName))
	if err != nil || string(data) != "license\n" {
		t.Errorf("reading through the link: %q %v", data, err)
	}

	wantID(t, m.Activate(ctx(), "0.3.0"), "installman.smoke_failed")
	if got := readLink(t, m); got != "0.2.0" {
		t.Errorf("after a failed smoke test the link is %q, want 0.2.0", got)
	}
	wantID(t, m.Activate(ctx(), "0.4.0"), "installman.not_found")
	wantID(t, m.Activate(ctx(), "../0.2.0"), "installman.not_found")

	// Switching removes nothing and leaves no temporary link.
	for _, name := range entries(t, m.appDir()) {
		if pkgman.Strings_HasPrefix(name, ".") {
			t.Errorf("left %s in app/", name)
		}
	}
	if list, _ := m.Installed(); len(list) != 3 {
		t.Errorf("switching changed the installed list: %+v", list)
	}
}

func TestActivateHang(t *testing.T) {
	needShell(t)
	m, _ := newManager(t, newKey(t))
	install(t, m, "0.1.0", "0.1.0", "")
	pkgman.OS_MkdirAll(m.appDir("0.2.0"), 0o755)
	writeExe(t, m.appDir("0.2.0", binaryName), hangScript)
	setCurrent(t, m, "0.1.0")

	// The smoke test has its own 15 second limit; a shorter run limit wins.
	c, cancel := pkgman.Context_WithTimeout(ctx(), pkgman.Time_Second/2)
	defer cancel()
	wantID(t, m.Activate(c, "0.2.0"), "installman.smoke_failed")
	if got := readLink(t, m); got != "0.1.0" {
		t.Errorf("link moved to %q", got)
	}
}

// prune removes what Prunable lists, as update does.
func prune(t *testing.T, m *Manager, keep int) []string {
	t.Helper()
	list, err := m.Prunable(m.Current(), keep)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		if err := m.Remove(v); err != nil {
			t.Fatal(err)
		}
	}
	return list
}

func TestPrune(t *testing.T) {
	needShell(t)
	m, _ := newManager(t, newKey(t))
	for _, v := range []string{"0.1.0", "0.2.0", "0.3.0", "0.4.0", "0.5.0", "0.6.0", "0.5.0-dev.1"} {
		install(t, m, v, v, "")
	}
	setCurrent(t, m, "0.5.0")
	m.Running = "0.1.0" // the oldest one is in use

	// Before a move to 0.6.0, the list is for 0.6.0 as the current one.
	before, err := m.Prunable("0.6.0", 2)
	if err != nil || pkgman.Strings_Join(before, ",") != "0.4.0,0.3.0,0.2.0" {
		t.Errorf("for 0.6.0: %v %v", before, err)
	}

	// A normal update: the running version is one of the two kept.
	m.Running = "0.5.0"
	before, err = m.Prunable("0.6.0", 2)
	if err != nil || pkgman.Strings_Join(before, ",") != "0.4.0,0.3.0,0.2.0,0.1.0" {
		t.Errorf("from 0.5.0 to 0.6.0: %v %v", before, err)
	}
	m.Running = "0.1.0"

	removed := prune(t, m, 2)
	// Kept: current 0.5.0, the two newest older (0.5.0-dev.1, 0.4.0) and the running 0.1.0.
	// Removed: 0.6.0 (newer than current), 0.3.0 and 0.2.0.
	wantRemoved := []string{"0.6.0", "0.3.0", "0.2.0"}
	if pkgman.Strings_Join(removed, ",") != pkgman.Strings_Join(wantRemoved, ",") {
		t.Errorf("removed %v, want %v", removed, wantRemoved)
	}
	var left []string
	list, _ := m.Installed()
	for _, in := range list {
		left = append(left, in.Version)
	}
	if got := pkgman.Strings_Join(left, ","); got != "0.5.0,0.5.0-dev.1,0.4.0,0.1.0" {
		t.Errorf("left %s", got)
	}

	// Keeping none still keeps the current and the running versions.
	if removed = prune(t, m, 0); pkgman.Strings_Join(removed, ",") != "0.5.0-dev.1,0.4.0" {
		t.Errorf("keep 0 removed %v", removed)
	}
	// Nothing left to remove.
	if removed = prune(t, m, 2); len(removed) != 0 {
		t.Errorf("second prune removed %v", removed)
	}
	// The current and the running versions are never removed.
	for _, v := range []string{"0.5.0", "0.1.0"} {
		wantID(t, m.Remove(v), "installman.in_use")
	}
	if list, _ := m.Installed(); len(list) != 2 {
		t.Errorf("left %v", list)
	}
}
