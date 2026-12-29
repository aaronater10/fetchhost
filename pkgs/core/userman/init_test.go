package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

// initManager is a Manager for init, with USER and PATH set so the
// shortcut step finds nothing to do.
func initManager(t *testing.T, script ...string) *testManager {
	t.Helper()
	m := newManager(t, script...)
	t.Setenv("USER", "alice")
	t.Setenv("PATH", "/nonexistent")
	return m
}

func TestInitFirstRun(t *testing.T) {
	m := initManager(t, "y", "", "", "password", alicePass, alicePass, "y", "n")
	out, err := m.Init(ctx())
	if err != nil || out != "Setup is done." {
		t.Fatalf("%q %v", out, err)
	}
	screen := m.out.String()
	if !pkgman.Strings_Contains(screen, "DISCLAIMER") || !pkgman.Strings_Contains(screen, `Added FH user "alice"`) ||
		!pkgman.Strings_Contains(screen, "Saved the settings.") {
		t.Errorf("screen:\n%s", screen)
	}
	if !m.disclaimerAccepted() || perm(t, m.disclaimerPath()) != 0o600 {
		t.Error("disclaimer not saved")
	}
	uc := m.load(t)
	if uc.Settings.DefaultAccount != "alice" || !uc.Settings.TerminalTitle || uc.Settings.PasswordVerification {
		t.Errorf("settings %+v", uc.Settings)
	}
	if q := m.ask.asked[1]; q != "line: FH user name [Enter = alice]:" {
		t.Errorf("name question %q", q)
	}
	noSecrets(t, "the screen", screen)

	// A second run does not show the disclaimer again.
	m.answer("n", "y", "", "y")
	m.out.Reset()
	if out, err := m.Init(ctx()); err != nil || out != "Setup is done." {
		t.Fatalf("second: %q %v", out, err)
	}
	if pkgman.Strings_Contains(m.out.String(), "DISCLAIMER") || m.ask.asked[0] != "yesno: Add another FH user? (y/n)" {
		t.Errorf("second run asked %v", m.ask.asked)
	}
	if uc := m.load(t); !uc.Settings.TerminalTitle || !uc.Settings.PasswordVerification || len(uc.Accounts) != 1 {
		t.Errorf("settings %+v", uc.Settings)
	}

	// Settings left alone: nothing saved.
	m.answer("n", "n")
	before := readText(t, m.Store.ConfFile)
	m.Init(ctx())
	if readText(t, m.Store.ConfFile) != before || len(m.ask.asked) != 2 {
		t.Errorf("asked %v", m.ask.asked)
	}

	// Another FH user, its name already taken first.
	m.answer("y", "alice", "bob", "", "password", bobPass, bobPass, "n")
	if _, err := m.Init(ctx()); err != nil || len(m.load(t).Accounts) != 2 {
		t.Fatalf("add another: %v", err)
	}
	if !pkgman.Strings_Contains(m.out.String(), `FH user "alice" already exists.`) {
		t.Error("no note for a taken name")
	}
}

func TestInitRefused(t *testing.T) {
	for _, answer := range []string{"n", "", "yes"} {
		m := initManager(t, answer)
		out, err := m.Init(ctx())
		if err != nil || out != "Setup stopped. Nothing was saved." {
			t.Errorf("%q: %q %v", answer, out, err)
		}
		if exists(m.disclaimerPath()) || exists(m.Store.ConfFile) || exists(m.Store.KeysDir) {
			t.Errorf("%q: something was saved", answer)
		}
	}
	m := initManager(t, "!stop")
	if _, err := m.Init(ctx()); err != errStopped || exists(m.disclaimerPath()) {
		t.Errorf("stopped: %v", err)
	}
	// Stopped while adding the first FH user.
	m = initManager(t, "y", "", "!stop")
	if _, err := m.Init(ctx()); err != errStopped || exists(m.Store.ConfFile) {
		t.Errorf("stopped in add: %v", err)
	}
}

func TestDisclaimerState(t *testing.T) {
	m := newManager(t)
	for text, ok := range map[string]bool{
		`{"accepted": "2026-01-02T03:04:05Z", "app_version": "0.1.0"}`:       true,
		`{"accepted": "2026-01-02T03:04:05Z", "app_version": "0.2.0"}`:       true,
		`{"accepted": "2026-01-02T03:04:05Z", "app_version": "v0.1.0"}`:      true,
		`{"accepted": "2026-01-02T03:04:05Z", "app_version": "0.0.9"}`:       false,
		`{"accepted": "2026-01-02T03:04:05Z", "app_version": "0.1.0-dev.1"}`: false,
		`{"accepted": "2026-01-02T03:04:05Z", "app_version": "junk"}`:        false,
		`{"app_version": "0.1.0"}`:                                           false,
		`{bad`:                                                               false,
	} {
		writeFile(t, m.disclaimerPath(), text, 0o600)
		if m.disclaimerAccepted() != ok {
			t.Errorf("%s: want %v", text, ok)
		}
	}
}

func TestAddAsked(t *testing.T) {
	m := initManager(t)
	t.Setenv("USER", "a b")
	uc := m.Store.Defaults()
	uc.Accounts["alice"] = Account{}
	m.answer("-x", "alice", "!stop")
	if _, err := m.addAsked(ctx(), uc); err != errStopped {
		t.Fatalf("%v", err)
	}
	if m.ask.asked[0] != "line: FH user name:" || len(m.ask.asked) != 3 {
		t.Errorf("asked %v", m.ask.asked)
	}
	m.answer("", "", "")
	_, err := m.addAsked(ctx(), uc)
	wantID(t, err, "userman.too_many_tries")
}

func TestAskToggle(t *testing.T) {
	m := newManager(t, "x", "Y")
	if v, err := m.askToggle(ctx(), "Show it?", false); err != nil || !v {
		t.Errorf("%v %v", v, err)
	}
	if m.ask.asked[0] != "line: Show it? (y/n, Enter = keep off):" || !pkgman.Strings_Contains(m.out.String(), "Type y or n.") {
		t.Errorf("asked %v", m.ask.asked)
	}
	m.answer("")
	if v, _ := m.askToggle(ctx(), "Show it?", true); !v || m.ask.asked[0] != "line: Show it? (y/n, Enter = keep on):" {
		t.Error("keep on")
	}
	m.answer("N")
	if v, _ := m.askToggle(ctx(), "Show it?", true); v {
		t.Error("n")
	}
	m.answer("a", "b", "c")
	_, err := m.askToggle(ctx(), "Show it?", true)
	wantID(t, err, "userman.too_many_tries")
}

func TestShortcutHelpers(t *testing.T) {
	if d := shortcutDirs("/h"); len(d) != 2 || d[0] != "/h/.local/bin" || d[1] != "/h/bin" {
		t.Errorf("got %v", d)
	}
	dir := t.TempDir()
	if !writableDir(dir) || writableDir(pkgman.Path_filepath_Join(dir, "missing")) {
		t.Error("writableDir")
	}
	file := pkgman.Path_filepath_Join(dir, "f")
	writeFile(t, file, "", 0o600)
	if writableDir(file) {
		t.Error("a file is not a folder")
	}
	for shell, file := range map[string]string{"/bin/zsh": "~/.zshrc", "/bin/bash": "~/.bashrc", "/bin/fish": "~/.profile", "": "~/.profile"} {
		t.Setenv("SHELL", shell)
		if pkgman.Runtime_GOOS == "darwin" && shell == "/bin/bash" {
			file = "~/.bash_profile"
		}
		if got := noShortcutDir(); !pkgman.Strings_HasSuffix(got, ">> "+file) || !pkgman.Strings_Contains(got, "mkdir -p ~/.local/bin") {
			t.Errorf("%s: %q", shell, got)
		}
	}
	if semverOf("0.1.0") != "v0.1.0" || semverOf("v0.1.0") != "v0.1.0" {
		t.Error("semverOf")
	}
}

// Under go test this program is a temporary build, so no shortcut is made.
func TestShortcutTemporaryBuild(t *testing.T) {
	exe, _ := pkgman.OS_Executable()
	if !pkgman.Strings_Contains(exe, "go-build") {
		t.Skip("not run by go test")
	}
	m := newManager(t)
	out, err := m.Shortcut(ctx())
	if err != nil || !pkgman.Strings_HasPrefix(out, "This is a temporary build") || len(m.ask.asked) != 0 {
		t.Errorf("%q %v", out, err)
	}
}

// TestShortcutChild runs offerLink in a copy of the test binary started by
// TestShortcut, so this program is not a temporary build.
func TestShortcutChild(t *testing.T) {
	if pkgman.OS_Getenv("FH_TEST_SHORTCUT_CHILD") != "1" {
		t.Skip("started by TestShortcut")
	}
	var script []string
	if a := pkgman.OS_Getenv("FH_TEST_ANSWERS"); a != "" {
		script = pkgman.Strings_Split(a, ",")
	}
	m := &Manager{Ask: &fakeAsk{script: script}, Out: &pkgman.Bytes_Buffer{}, LinkTarget: pkgman.OS_Getenv("FH_TEST_LINK_TARGET")}
	out, err := m.offerLink(ctx())
	if err != nil {
		out = "ERR " + err.Error()
	}
	pkgman.Fmt_Println("RESULT " + pkgman.Strconv_Quote(out))
}

func TestShortcut(t *testing.T) {
	self, err := pkgman.OS_Executable()
	if err != nil {
		t.Skip("cannot find the test binary")
	}
	data, err := pkgman.OS_ReadFile(self)
	if err != nil {
		t.Skip("cannot read the test binary")
	}
	exe := pkgman.Path_filepath_Join(t.TempDir(), "fetchhost")
	if err := pkgman.OS_WriteFile(exe, data, 0o755); err != nil {
		t.Fatal(err)
	}
	exe, _ = pkgman.Path_filepath_EvalSymlinks(exe)

	runAs := func(t *testing.T, exe, target, home, path, answers string) string {
		t.Helper()
		cmd := pkgman.OS_exec_CommandContext(ctx(), exe, "-test.run=^TestShortcutChild$", "-test.count=1")
		cmd.Env = []string{"FH_TEST_SHORTCUT_CHILD=1", "HOME=" + home, "PATH=" + path, "FH_TEST_ANSWERS=" + answers, "FH_TEST_LINK_TARGET=" + target, "SHELL=/bin/sh"}
		raw, err := cmd.Output()
		for _, line := range pkgman.Strings_Split(string(raw), "\n") {
			if q, ok := pkgman.Strings_CutPrefix(line, "RESULT "); ok {
				out, _ := pkgman.Strconv_Unquote(q)
				return out
			}
		}
		t.Fatalf("no result: %v\n%s", err, raw)
		return ""
	}
	run := func(t *testing.T, home, path, answers string) string {
		t.Helper()
		return runAs(t, exe, "", home, path, answers)
	}
	type dirs struct{ home, local, bin string }
	newHome := func(t *testing.T) dirs {
		// The temp folder can be behind a link, as on macOS.
		h, err := pkgman.Path_filepath_EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return dirs{h, pkgman.Path_filepath_Join(h, ".local", "bin"), pkgman.Path_filepath_Join(h, "bin")}
	}
	linkTo := func(t *testing.T, link string) string {
		t.Helper()
		got, err := pkgman.Path_filepath_EvalSymlinks(link)
		if err != nil {
			return ""
		}
		return got
	}

	t.Run("made in ~/.local/bin first", func(t *testing.T) {
		d := newHome(t)
		out := run(t, d.home, d.bin+":"+d.local+":/usr/bin", "y")
		link := pkgman.Path_filepath_Join(d.local, "fh")
		if !pkgman.Strings_HasPrefix(out, `Made "fh" command shortcut: "`+link+`" -> "`+exe+`"`) || linkTo(t, link) != exe {
			t.Fatalf("got %q", out)
		}
		if p := perm(t, d.local); p != shortcutDirMode {
			t.Errorf("made folder mode %o", p)
		}
		if exists(d.bin) {
			t.Error("~/bin was made too")
		}
		// Again: it is there already.
		if out := run(t, d.home, d.local, ""); !pkgman.Strings_HasPrefix(out, `The "fh" command shortcut is already created`) {
			t.Errorf("again: %q", out)
		}
	})
	t.Run("~/bin when only it is on PATH, written with ~", func(t *testing.T) {
		d := newHome(t)
		out := run(t, d.home, "~/bin:/usr/bin", "y")
		if link := pkgman.Path_filepath_Join(d.bin, "fh"); linkTo(t, link) != exe {
			t.Errorf("got %q", out)
		}
	})
	t.Run("answer n", func(t *testing.T) {
		d := newHome(t)
		if out := run(t, d.home, d.local, "n"); out != `Did not make the "fh" command shortcut.` || exists(pkgman.Path_filepath_Join(d.local, "fh")) {
			t.Errorf("got %q", out)
		}
	})
	t.Run("another program is never replaced", func(t *testing.T) {
		d := newHome(t)
		mine := pkgman.Path_filepath_Join(d.local, "fh")
		writeFile(t, mine, "#!/bin/sh\n", 0o755)
		out := run(t, d.home, d.local, "y")
		if out != `No "fh" command shortcut made: "`+mine+`" is another program. Remove or rename it, then run init-shortcut again.` {
			t.Errorf("got %q", out)
		}
		if readText(t, mine) != "#!/bin/sh\n" {
			t.Error("the other program changed")
		}
		// A link to another program counts too.
		pkgman.OS_Remove(mine)
		other := pkgman.Path_filepath_Join(d.home, "tool")
		writeFile(t, other, "x", 0o755)
		pkgman.OS_Symlink(other, mine)
		if out := run(t, d.home, d.local, "y"); !pkgman.Strings_Contains(out, "is another program") || linkTo(t, mine) != other {
			t.Errorf("link: %q", out)
		}
		// With ~/bin also on PATH, it goes there instead.
		if out := run(t, d.home, d.local+":"+d.bin, "y"); linkTo(t, pkgman.Path_filepath_Join(d.bin, "fh")) != exe {
			t.Errorf("fallback: %q", out)
		}
	})
	t.Run("an installed copy's shortcut follows updates", func(t *testing.T) {
		d := newHome(t)
		app := pkgman.Path_filepath_Join(d.home, "client", "app")
		v1 := pkgman.Path_filepath_Join(app, "0.1.0", "fetchhost")
		v2 := pkgman.Path_filepath_Join(app, "0.1.1", "fetchhost")
		current := pkgman.Path_filepath_Join(app, "current")
		target := pkgman.Path_filepath_Join(current, "fetchhost")
		for _, v := range []string{v1, v2} {
			pkgman.OS_MkdirAll(pkgman.Path_filepath_Dir(v), 0o755)
			if err := pkgman.OS_WriteFile(v, data, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		pkgman.OS_Symlink("0.1.0", current)
		link := pkgman.Path_filepath_Join(d.local, "fh")
		dest := func() string { s, _ := pkgman.OS_Readlink(link); return s }

		out := runAs(t, v1, target, d.home, d.local, "y")
		if dest() != target || linkTo(t, link) != v1 {
			t.Errorf("made: %q -> %q", out, dest())
		}
		// After an update the same shortcut runs the new version.
		pkgman.OS_Remove(current)
		pkgman.OS_Symlink("0.1.1", current)
		if got := linkTo(t, link); got != v2 {
			t.Errorf("after an update it runs %q", got)
		}
		// Asked by either version, it is there already.
		for _, v := range []string{v1, v2} {
			if out := runAs(t, v, target, d.home, d.local, ""); !pkgman.Strings_Contains(out, "is already created") {
				t.Errorf("again: %q", out)
			}
		}
		// A link to one version's folder is replaced.
		for _, v := range []string{v1, v2} {
			pkgman.OS_Remove(link)
			pkgman.OS_Symlink(v, link)
			if out := runAs(t, v2, target, d.home, d.local, "y"); dest() != target {
				t.Errorf("fixed link %q: %q", v, out)
			}
		}
		// The user's own link to the install folder's fh is kept.
		inner := pkgman.Path_filepath_Join(d.home, "client", "fh")
		pkgman.OS_Symlink("app/current/fetchhost", inner)
		pkgman.OS_Remove(link)
		pkgman.OS_Symlink(inner, link)
		if out := runAs(t, v2, target, d.home, d.local, ""); !pkgman.Strings_Contains(out, "is already created") || dest() != inner {
			t.Errorf("own link: %q", out)
		}
	})
	t.Run("an older fetchhost link is replaced", func(t *testing.T) {
		d := newHome(t)
		link := pkgman.Path_filepath_Join(d.local, "fh")
		pkgman.OS_MkdirAll(d.local, 0o700)
		pkgman.OS_Symlink(pkgman.Path_filepath_Join(d.home, "old", "fetchhost"), link)
		if out := run(t, d.home, d.local, "y"); linkTo(t, link) != exe {
			t.Errorf("got %q", out)
		}
	})
	t.Run("no usable folder on PATH", func(t *testing.T) {
		d := newHome(t)
		out := run(t, d.home, "/usr/bin:"+pkgman.Path_filepath_Join(d.home, "go", "bin"), "y")
		t.Setenv("SHELL", "/bin/sh") // as the child has it
		if out != noShortcutDir() || exists(d.local) || exists(d.bin) {
			t.Errorf("got %q", out)
		}
	})
	t.Run("a folder that cannot be written is skipped", func(t *testing.T) {
		d := newHome(t)
		pkgman.OS_MkdirAll(d.local, 0o500)
		defer pkgman.OS_Chmod(d.local, 0o700)
		if writableDir(d.local) {
			t.Skip("folder permissions are not enforced for this user")
		}
		if out := run(t, d.home, d.local+":"+d.bin, "y"); linkTo(t, pkgman.Path_filepath_Join(d.bin, "fh")) != exe {
			t.Errorf("got %q", out)
		}
	})
	t.Run("stopped at the question", func(t *testing.T) {
		d := newHome(t)
		if out := run(t, d.home, d.local, ""); out != "ERR stopped" {
			t.Errorf("got %q", out)
		}
	})
}
