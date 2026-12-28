package installman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

// unpacked makes a folder like an unpacked release and returns its Setup.
func unpacked(t *testing.T, version, reported string, license bool) *Setup {
	t.Helper()
	dir := t.TempDir()
	exe := pkgman.Path_filepath_Join(dir, binaryName)
	writeExe(t, exe, appScript(reported))
	if license {
		pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, licenseName), []byte("license\n"), 0o600)
	}
	return &Setup{Exe: exe, Version: version}
}

// tree lists everything below dir, with links as name->target.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	pkgman.Path_filepath_WalkDir(dir, func(path string, d pkgman.IO_fs_DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := pkgman.Path_filepath_Rel(dir, path)
		if target, lerr := pkgman.OS_Readlink(path); lerr == nil {
			rel += "->" + target
		}
		if rel != "." {
			out = append(out, rel)
		}
		return nil
	})
	return pkgman.Strings_Join(out, " ")
}

func TestSetupInstall(t *testing.T) {
	needShell(t)
	s := unpacked(t, "0.1.0-dev.1", "0.1.0-dev.1", true)
	typed := pkgman.Path_filepath_Join(t.TempDir(), "new", "fh client")
	folder, err := s.Folder(typed)
	if err != nil || folder != typed {
		t.Fatalf("%q %v", folder, err)
	}
	if _, serr := pkgman.OS_Lstat(pkgman.Path_filepath_Dir(typed)); serr == nil {
		t.Fatal("Folder made something")
	}
	if err := s.Install(ctx(), folder); err != nil {
		t.Fatalf("%v %v", err, err.Cause)
	}
	want := "app app/0.1.0-dev.1 app/0.1.0-dev.1/LICENSE app/0.1.0-dev.1/fetchhost app/current->0.1.0-dev.1 fh->app/current/fetchhost tmp"
	if got := tree(t, folder); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	for name, mode := range map[string]pkgman.IO_fs_FileMode{"fetchhost": exeMode, "LICENSE": fileMode} {
		info, _ := pkgman.OS_Stat(pkgman.Path_filepath_Join(folder, "app/0.1.0-dev.1", name))
		if info.Mode().Perm() != mode {
			t.Errorf("%s mode %v", name, info.Mode())
		}
	}

	// The version commands accept the result as an install, also after a move.
	moved := pkgman.Path_filepath_Join(t.TempDir(), "moved")
	if err := pkgman.OS_Rename(folder, moved); err != nil {
		t.Fatal(err)
	}
	m := &Manager{Root: moved, Running: "0.1.0-dev.1"}
	list, err := m.Installed()
	if err != nil || len(list) != 1 || !list[0].Current {
		t.Errorf("installed %+v %v", list, err)
	}
	if err := m.Activate(ctx(), "0.1.0-dev.1"); err != nil {
		t.Error(err)
	}
}

func TestSetupEmptyFolderAndNoLicense(t *testing.T) {
	needShell(t)
	s := unpacked(t, "0.1.0", "0.1.0", false)
	dir := t.TempDir()
	if err := s.Install(ctx(), dir); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, dir); got != "app app/0.1.0 app/0.1.0/fetchhost app/current->0.1.0 fh->app/current/fetchhost tmp" {
		t.Error(got)
	}
	// A license that is a link is not followed.
	s = unpacked(t, "0.1.0", "0.1.0", false)
	pkgman.OS_Symlink("/etc/hostname", pkgman.Path_filepath_Join(pkgman.Path_filepath_Dir(s.Exe), licenseName))
	dir = t.TempDir()
	if err := s.Install(ctx(), dir); err != nil {
		t.Fatal(err)
	}
	if pkgman.Strings_Contains(tree(t, dir), licenseName) {
		t.Error("a linked license was copied")
	}
}

func TestSetupFolder(t *testing.T) {
	s := &Setup{Exe: "/x/fetchhost", Version: "0.1.0"}
	for _, typed := range []string{"", "  "} {
		folder, err := s.Folder(typed)
		if err != nil || !pkgman.Path_filepath_IsAbs(folder) || pkgman.Path_filepath_Base(folder) != "fh_client" {
			t.Errorf("default %q %v", folder, err)
		}
	}
	dir := t.TempDir()
	file := pkgman.Path_filepath_Join(dir, "file")
	pkgman.OS_WriteFile(file, nil, 0o644)
	_, err := s.Folder(dir) // holds a file
	wantID(t, err, "installman.setup_folder_used")
	_, err = s.Folder(file)
	wantID(t, err, "installman.setup_folder_used")
	link := pkgman.Path_filepath_Join(dir, "link")
	pkgman.OS_Symlink("nowhere", link)
	_, err = s.Folder(link)
	wantID(t, err, "tools.folder_bad")

	_, err = (&Setup{Exe: "/x/app/0.1.0/fetchhost", Version: "0.1.0", Installed: true}).Folder("new")
	wantID(t, err, "installman.already_installed")
	for _, v := range []string{"", "v0.1.0", "1.0", "../x"} {
		_, err = (&Setup{Version: v}).Folder("new")
		wantID(t, err, "installman.bad_version")
	}
}

func TestSetupFailureRemovesOnlyItsOwn(t *testing.T) {
	needShell(t)
	stopped, cancel := pkgman.Context_WithCancel(ctx())
	cancel()
	noExe := &Setup{Exe: pkgman.Path_filepath_Join(t.TempDir(), "gone"), Version: "0.1.0"}
	cases := map[string]struct {
		s   *Setup
		ctx pkgman.Context_Context
	}{
		"wrong version": {unpacked(t, "0.1.0", "0.2.0", true), ctx()},
		"no program":    {noExe, ctx()},
		"stopped":       {unpacked(t, "0.1.0", "0.1.0", true), stopped},
	}
	for name, c := range cases {
		parent := t.TempDir()
		pkgman.OS_WriteFile(pkgman.Path_filepath_Join(parent, "keep"), nil, 0o644)
		wantID(t, c.s.Install(c.ctx, pkgman.Path_filepath_Join(parent, "a", "b")), "installman.setup_failed")
		if got := tree(t, parent); got != "keep" {
			t.Errorf("%s left %s", name, got)
		}
		// An empty folder that was there before stays.
		wantID(t, c.s.Install(c.ctx, pkgman.Path_filepath_Join(parent, "keep")), "installman.setup_folder_used")
		empty := t.TempDir()
		wantID(t, c.s.Install(c.ctx, empty), "installman.setup_failed")
		if _, err := pkgman.OS_Stat(empty); err != nil || tree(t, empty) != "" {
			t.Errorf("%s: %v %s", name, err, tree(t, empty))
		}
	}
	// A parent that is a file.
	parent := t.TempDir()
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(parent, "file"), nil, 0o644)
	s := unpacked(t, "0.1.0", "0.1.0", true)
	if err := s.Install(ctx(), pkgman.Path_filepath_Join(parent, "file", "x")); err == nil {
		t.Error("installed below a file")
	}
}

func TestMadePaths(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return pkgman.Path_filepath_Join(dir, name) }
	pkgman.OS_WriteFile(at("there"), []byte("mine"), 0o644)
	var m madePaths
	if m.dir(at("there")) == nil || m.link(at("there"), "x") == nil || m.copy(at("there"), at("there"), 0o644) == nil {
		t.Error("something there was replaced")
	}
	if m.dir(at("d")) != nil || m.link(at("d/l"), "x") != nil || len(m) != 2 {
		t.Fatalf("made %v", m)
	}
	pkgman.OS_WriteFile(at("d/other"), nil, 0o644) // not made by m, so d stays
	m.remove()
	if got := tree(t, dir); got != "d d/other there" {
		t.Error(got)
	}
	if data, _ := pkgman.OS_ReadFile(at("there")); string(data) != "mine" {
		t.Error("changed")
	}
}
