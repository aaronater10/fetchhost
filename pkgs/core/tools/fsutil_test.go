package tools_test

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/tools"
)

func join(parts ...string) string { return pkgman.Path_filepath_Join(parts...) }

func TestEnsureDir(t *testing.T) {
	root := t.TempDir()
	deep := join(root, "a", "b", "c")
	if err := tools.EnsureDir(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := perm(t, deep); got != 0o700 {
		t.Errorf("new folder mode %o, want 700", got)
	}

	// An existing folder is accepted and gets the mode.
	if err := pkgman.OS_Chmod(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := tools.EnsureDir(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := perm(t, deep); got != 0o700 {
		t.Errorf("existing folder mode %o, want 700", got)
	}

	f := join(root, "file")
	writeFile(t, f, "x", 0o600)
	wantID(t, tools.EnsureDir(f, 0o700), "tools.folder_bad")
}

func TestFixModes(t *testing.T) {
	root := t.TempDir()
	sub := join(root, "sub")
	if err := pkgman.OS_Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	pkgman.OS_Chmod(sub, 0o755)
	open := join(sub, "open")
	writeFile(t, open, "x", 0o666)
	ro := join(root, "readonly")
	writeFile(t, ro, "x", 0o400)

	// A link to a file outside the root is not followed.
	outside := join(t.TempDir(), "outside")
	writeFile(t, outside, "x", 0o666)
	if err := pkgman.OS_Symlink(outside, join(root, "link")); err != nil {
		t.Fatal(err)
	}

	if err := tools.FixModes(root, 0o700, 0o600); err != nil {
		t.Fatal(err)
	}
	want := map[string]pkgman.IO_fs_FileMode{root: 0o700, sub: 0o700, open: 0o600, ro: 0o400, outside: 0o666}
	for path, mode := range want {
		if got := perm(t, path); got != mode {
			t.Errorf("%s mode %o, want %o", path, got, mode)
		}
	}
}

// onlyFile fails unless dir holds exactly the one named entry.
func onlyFile(t *testing.T, dir, name string) {
	t.Helper()
	entries, err := pkgman.OS_ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != name {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("folder holds %v, want only %s", names, name)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := join(dir, "user.conf")
	if err := tools.WriteFileAtomic(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "one" {
		t.Errorf("got %q", got)
	}
	if got := perm(t, path); got != 0o600 {
		t.Errorf("mode %o, want 600", got)
	}

	// Replacing a read-only file works and sets the new mode.
	pkgman.OS_Chmod(path, 0o400)
	if err := tools.WriteFileAtomic(path, []byte("two"), 0o640); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "two" {
		t.Errorf("got %q", got)
	}
	if got := perm(t, path); got != 0o640 {
		t.Errorf("mode %o, want 640", got)
	}
	onlyFile(t, dir, "user.conf")

	// A missing folder fails and creates nothing.
	missing := join(dir, "missing", "user.conf")
	wantID(t, tools.WriteFileAtomic(missing, []byte("x"), 0o600), "tools.file_write")
	onlyFile(t, dir, "user.conf")
}

func TestWriteFileAtomicKeepsOld(t *testing.T) {
	dir := join(t.TempDir(), "locked")
	if err := pkgman.OS_Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := join(dir, "user.conf")
	writeFile(t, path, "old", 0o600)
	pkgman.OS_Chmod(dir, 0o500)
	t.Cleanup(func() { pkgman.OS_Chmod(dir, 0o700) })

	// A user who can write in a read-only folder (root) cannot test this.
	probe := join(dir, "probe")
	if pkgman.OS_WriteFile(probe, nil, 0o600) == nil {
		pkgman.OS_Remove(probe)
		t.Skip("folder permissions are not enforced for this user")
	}

	wantID(t, tools.WriteFileAtomic(path, []byte("new"), 0o600), "tools.file_write")
	if got := readFile(t, path); got != "old" {
		t.Errorf("old file changed to %q", got)
	}
	onlyFile(t, dir, "user.conf")
}

func TestFileSHA256(t *testing.T) {
	path := join(t.TempDir(), "data")
	writeFile(t, path, "some data\n", 0o600)
	got, err := tools.FileSHA256(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := tools.SHA256Hex([]byte("some data\n")); got != want {
		t.Errorf("FileSHA256 = %s, want %s", got, want)
	}
	_, err = tools.FileSHA256(join(t.TempDir(), "missing"))
	wantID(t, err, "tools.file_read")
}

func TestReplaceSymlink(t *testing.T) {
	dir := t.TempDir()
	for _, v := range []string{"0.1.0", "0.2.0"} {
		if err := pkgman.OS_Mkdir(join(dir, v), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, join(dir, v, "name"), v, 0o644)
	}
	link := join(dir, "current")

	// A relative target resolves from the link's folder.
	if err := tools.ReplaceSymlink(link, "0.1.0"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, join(link, "name")); got != "0.1.0" {
		t.Errorf("through link: %q", got)
	}

	if err := tools.ReplaceSymlink(link, "0.2.0"); err != nil {
		t.Fatal(err)
	}
	if target, err := pkgman.OS_Readlink(link); err != nil || target != "0.2.0" {
		t.Errorf("link points at %q (%v), want 0.2.0", target, err)
	}
	if got := readFile(t, join(link, "name")); got != "0.2.0" {
		t.Errorf("through link: %q", got)
	}

	// No temporary link is left behind.
	entries, _ := pkgman.OS_ReadDir(dir)
	for _, e := range entries {
		if tools.IsTempName(e.Name()) {
			t.Errorf("left behind %s", e.Name())
		}
	}
	if len(entries) != 3 {
		t.Errorf("want 3 entries, got %d", len(entries))
	}

	wantID(t, tools.ReplaceSymlink(join(dir, "missing", "current"), "0.1.0"), "tools.link_bad")
}

func TestIsTempName(t *testing.T) {
	cases := map[string]bool{
		".user.conf.tmp-123": true,
		".a.tmp-x":           true,
		"user.conf.tmp-123":  false, // no leading dot
		".tmp-123":           false, // no name
		".a.tmp-":            false, // no suffix
		".user.conf":         false,
		"":                   false,
	}
	for name, want := range cases {
		if got := tools.IsTempName(name); got != want {
			t.Errorf("IsTempName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestRemoveOldTemps(t *testing.T) {
	dir := t.TempDir()
	old := pkgman.Time_Now().Add(-2 * pkgman.Time_Hour)
	age := func(name string) {
		if err := pkgman.OS_Chtimes(join(dir, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, join(dir, ".user.conf.tmp-old"), "x", 0o600)
	age(".user.conf.tmp-old")
	writeFile(t, join(dir, ".user.conf.tmp-new"), "x", 0o600)
	writeFile(t, join(dir, "user.conf"), "x", 0o600)
	age("user.conf")
	writeFile(t, join(dir, "notes.tmp-old"), "x", 0o600)
	age("notes.tmp-old")
	if err := pkgman.OS_Mkdir(join(dir, ".folder.tmp-old"), 0o700); err != nil {
		t.Fatal(err)
	}
	age(".folder.tmp-old")
	if err := pkgman.OS_Mkdir(join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, join(dir, "sub", ".deep.tmp-old"), "x", 0o600)
	pkgman.OS_Chtimes(join(dir, "sub", ".deep.tmp-old"), old, old)

	removed, err := tools.RemoveOldTemps(dir, pkgman.Time_Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != ".user.conf.tmp-old" {
		t.Errorf("removed %v, want only .user.conf.tmp-old", removed)
	}
	for _, name := range []string{".user.conf.tmp-new", "user.conf", "notes.tmp-old", ".folder.tmp-old", join("sub", ".deep.tmp-old")} {
		if _, err := pkgman.OS_Lstat(join(dir, name)); err != nil {
			t.Errorf("%s was removed", name)
		}
	}

	_, err = tools.RemoveOldTemps(join(dir, "missing"), pkgman.Time_Hour)
	wantID(t, err, "tools.folder_bad")
}
