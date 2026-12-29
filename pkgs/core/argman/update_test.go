package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/gitman"
	"fetchhost/pkgs/core/installman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// fakeAsk answers questions without a terminal and keeps what was asked.
type fakeAsk struct {
	line  string
	yes   bool
	err   error
	asked []string
}

func (f *fakeAsk) AskLine(_ pkgman.Context_Context, p string) (string, error) {
	f.asked = append(f.asked, p)
	return f.line, f.err
}

func (f *fakeAsk) AskYesNo(_ pkgman.Context_Context, p string) (bool, error) {
	f.asked = append(f.asked, p)
	return f.yes, f.err
}

func (f *fakeAsk) AskSecret(pkgman.Context_Context, string) (models.Secret, error) {
	return models.Secret{}, f.err
}

// freshRepo is a DB repo that was cloned but never checked out.
type freshRepo struct{ models.DBRepo }

func (freshRepo) Status() (models.DBRepoStatus, *models.AppError) {
	return models.DBRepoStatus{Fresh: true}, nil
}

// unknownSetup installs 0.1.0 (current) and 0.2.0, whose saved breaking
// information is missing and whose release cannot be found.
func unknownSetup(t *testing.T, ask *fakeAsk, confirm bool) (HandlerInput, *installman.Manager) {
	t.Helper()
	if _, err := pkgman.OS_Stat("/bin/sh"); err != nil {
		t.Skip("needs /bin/sh")
	}
	root := t.TempDir()
	for _, v := range []string{"0.1.0", "0.2.0"} {
		dir := pkgman.Path_filepath_Join(root, "app", v)
		pkgman.OS_MkdirAll(dir, 0o755)
		script := "#!/bin/sh\necho \"fetchhost: " + v + "\"\n"
		if err := pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, "fetchhost"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(root, "app", "0.1.0", models.AppBreakingFile), []byte(`{"breaking": false, "note": ""}`), 0o644)
	if err := pkgman.OS_Symlink("0.1.0", pkgman.Path_filepath_Join(root, "app", "current")); err != nil {
		t.Fatal(err)
	}
	apps := &installman.Manager{Root: root, Running: "0.1.0", Source: installman.LocalReleases{Dir: t.TempDir()},
		GOOS: "linux", GOARCH: "amd64", MaxDownload: 1 << 20}
	db := &gitman.Manager{Repo: freshRepo{}}
	return HandlerInput{
		Value: "0.2.0", Ctx: pkgman.Context_Background(), Apps: apps,
		DBRepo: db, DBRepoFor: func(string) *gitman.Manager { return db },
		ConfirmUpdates: confirm, Ask: ask,
	}, apps
}

const unknownQuestion = "Version 0.2.0 may be a breaking move (its saved breaking information could not be read). Continue? (y/n)"

func TestUnknownBreakingQuestion(t *testing.T) {
	noTerminal := models.NewAppError("tools.no_terminal", nil)
	cases := []struct {
		name    string
		ask     fakeAsk
		confirm bool
		id      string // the error, or "" when the switch goes ahead
	}{
		{"yes", fakeAsk{yes: true}, false, ""},
		{"yes after choosing the app", fakeAsk{line: "a", yes: true}, true, ""},
		{"no", fakeAsk{yes: false}, false, "argman.nothing_changed"},
		{"no terminal", fakeAsk{err: noTerminal}, false, "argman.breaking_no_terminal"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ask := c.ask
			in, apps := unknownSetup(t, &ask, c.confirm)
			out, err := appCmd(moveSwitch)(in)
			want := []string{unknownQuestion}
			if c.confirm {
				want = []string{question(moveSwitch, "0.1.0", "0.2.0", "v0.2.0"), unknownQuestion}
			}
			if pkgman.Strings_Join(ask.asked, "\n--\n") != pkgman.Strings_Join(want, "\n--\n") {
				t.Errorf("asked:\n%s", pkgman.Strings_Join(ask.asked, "\n--\n"))
			}
			if c.id == "" {
				if err != nil || !pkgman.Strings_HasPrefix(out, "Switched the app from 0.1.0 to 0.2.0.") || apps.Current() != "0.2.0" {
					t.Errorf("got %q %v, current %s", out, err, apps.Current())
				}
				return
			}
			if err == nil || err.ID != c.id || !PlainErrors[c.id] {
				t.Errorf("got %q %v, want %s", out, err, c.id)
			}
			if apps.Current() != "0.1.0" {
				t.Errorf("current moved to %s", apps.Current())
			}
		})
	}
}

func TestVersionListUnknown(t *testing.T) {
	in, _ := unknownSetup(t, &fakeAsk{}, false)
	out, err := runVersionList(in)
	if err != nil || !pkgman.Strings_Contains(out, "installed, breaking: unknown") {
		t.Errorf("got %q %v", out, err)
	}
}

// moveCase is one app move and where each side ends up.
type moveCase struct {
	name      string
	mv        appMove
	value     string
	dbStart   string // DB tag before the move
	app, dbTo string // app version and DB tag after a and d
	question  string
}

func moveCases() []moveCase {
	return []moveCase{
		{"update", moveUpdate, "", "v0.1.0", "0.2.0", "v0.2.0", "fh db-update"},
		{"version-rollback", moveRollback, "", "v0.2.0", "0.0.9", "v0.1.0", "fh db-rollback"},
		{"version-switch", moveSwitch, "0.2.0", "v0.1.0", "0.2.0", "v0.2.0", "fh db-switch v0.2.0"},
	}
}

func TestAppOrDBQuestion(t *testing.T) {
	for _, c := range moveCases() {
		for _, answer := range []string{"a", "A", "d", "D", "b", "n", "N", "", "x", "ad", " a", "a ", "yes"} {
			t.Run(c.name+" "+pkgman.Strconv_Quote(answer), func(t *testing.T) {
				w := newWorld(t)
				w.moveDB(t, c.dbStart)
				before := w.dbAt()
				w.in.Value = c.value
				w.ask.script = []string{answer}
				out, err := appCmd(c.mv)(w.in)

				q := w.ask.asked
				if len(q) != 1 || !pkgman.Strings_Contains(q[0], "(same as \""+c.question+"\")") || !pkgman.Strings_HasSuffix(q[0], "Choose (a/d/b/n):") {
					t.Fatalf("asked %q", q)
				}
				appTo, dbTo := w.apps.Current(), w.dbAt()
				switch pkgman.Strings_ToLower(answer) {
				case "a":
					if err != nil || appTo != c.app || dbTo != before || !pkgman.Strings_HasPrefix(out, "Switched the app from 0.1.0 to "+c.app+".") {
						t.Errorf("a: %q %v app %s db %s", out, err, appTo, dbTo)
					}
				case "d":
					if err != nil || appTo != "0.1.0" || !pkgman.Strings_HasPrefix(dbTo, c.dbTo+" ") || !pkgman.Strings_HasPrefix(out, "Moved the database from "+before) {
						t.Errorf("d: %q %v app %s db %s", out, err, appTo, dbTo)
					}
				case "b":
					if err != nil || appTo != c.app || !pkgman.Strings_HasPrefix(dbTo, c.dbTo+" ") || !pkgman.Strings_HasPrefix(out, "Moved the database from "+before) ||
						w.out.String() != "Switched the app from 0.1.0 to "+c.app+".\n" {
						t.Errorf("b: %q %v app %s db %s out %q", out, err, appTo, dbTo, w.out.String())
					}
				default:
					// n, empty and any other answer.
					if out != "" || err == nil || err.ID != "argman.nothing_changed" || errman.Text(err) != "Nothing was changed." ||
						appTo != "0.1.0" || dbTo != before || pkgman.Strings_Contains(w.installed(t), c.app) {
						t.Errorf("%q: %q %v app %s db %s", answer, out, err, appTo, dbTo)
					}
				}
			})
		}
	}
}

func TestQuestionText(t *testing.T) {
	want := "This can update the fetchhost app from 0.1.0 to 0.2.0, the DB, or both.\n" +
		"What do you want to update?\n" +
		"  a) the app, to 0.2.0\n" +
		"  d) the DB only (same as \"fh db-update\")\n" +
		"  b) both: the app to 0.2.0, then the DB (same as \"fh db-update\")\n" +
		"  n) nothing, cancel\n" +
		"Choose (a/d/b/n):"
	if got := question(moveUpdate, "0.1.0", "0.2.0", ""); got != want {
		t.Errorf("got:\n%s", got)
	}
	if got := question(moveRollback, "0.1.0", "0.0.9", ""); !pkgman.Strings_HasPrefix(got, "This can roll back the fetchhost app from 0.1.0 to 0.0.9, the DB, or both.\n") ||
		!pkgman.Strings_Contains(got, "What do you want to roll back?") {
		t.Errorf("rollback:\n%s", got)
	}
	if got := question(moveSwitch, "0.1.0", "0.2.0", "v0.2.0"); !pkgman.Strings_HasPrefix(got, "This can switch the fetchhost app from 0.1.0 to 0.2.0, the DB, or both.\n") ||
		!pkgman.Strings_Contains(got, "What do you want to switch?") || !pkgman.Strings_Contains(got, `(same as "fh db-switch v0.2.0")`) {
		t.Errorf("switch:\n%s", got)
	}
}

func TestConfirmUpdatesOff(t *testing.T) {
	for _, c := range moveCases() {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.moveDB(t, c.dbStart)
			before := w.dbAt()
			w.in.Value, w.in.ConfirmUpdates = c.value, false
			out, err := appCmd(c.mv)(w.in)
			if err != nil || w.apps.Current() != c.app || w.dbAt() != before || len(w.ask.asked) != 0 || len(w.dbAsk.asked) != 0 {
				t.Errorf("%q %v app %s db %s asked %v", out, err, w.apps.Current(), w.dbAt(), w.ask.asked)
			}
		})
	}
}

func TestConfirmNoTerminal(t *testing.T) {
	for _, c := range moveCases() {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			before := w.dbAt()
			w.in.Value = c.value
			w.ask.err = models.NewAppError("tools.no_terminal", nil)
			_, err := appCmd(c.mv)(w.in)
			wantID(t, err, "argman.confirm_no_terminal")
			want := `Nothing was changed. This needs a terminal to confirm, or set "confirm_updates": false in user.conf.`
			if errman.Text(err) != want || !PlainErrors[err.ID] || w.apps.Current() != "0.1.0" || w.dbAt() != before || w.installed(t) != "0.1.0 current" {
				t.Errorf("%q app %s", errman.Text(err), w.apps.Current())
			}
		})
	}
	// Any other failure, such as Ctrl-C, passes through.
	w := newWorld(t)
	w.ask.err = models.NewAppError("tools.stopped", nil)
	_, err := appCmd(moveUpdate)(w.in)
	wantID(t, err, "tools.stopped")
	w.ask.err = pkgman.Context_Canceled
	_, err = appCmd(moveUpdate)(w.in)
	wantID(t, err, "errman.internal")
}

func TestBothChecksFirst(t *testing.T) {
	// The DB tip needs fetchhost 0.2.0: the running app cannot read it, the
	// target app can.
	w := newWorld(t)
	w.moveDB(t, "v0.1.0")
	w.dbRelease(t, "0.3.0", "0.2.0")
	before := w.dbAt()
	w.ask.script = []string{"d"}
	_, err := appCmd(moveUpdate)(w.in)
	wantID(t, err, "gitman.needs_newer")
	if w.dbAt() != before || w.apps.Current() != "0.1.0" {
		t.Error("d changed something")
	}
	w.ask.script = []string{"b"}
	out, err := appCmd(moveUpdate)(w.in)
	if err != nil || w.apps.Current() != "0.2.0" || !pkgman.Strings_HasPrefix(w.dbAt(), "v0.3.0 ") || !pkgman.Strings_HasSuffix(out, "to v0.3.0 ("+w.short(t, "v0.3.0")+").") {
		t.Errorf("b: %q %v app %s db %s", out, err, w.apps.Current(), w.dbAt())
	}

	// The DB tip needs a fetchhost newer than the target: both are refused.
	w = newWorld(t)
	w.moveDB(t, "v0.1.0")
	w.dbRelease(t, "0.3.0", "0.5.0")
	before = w.dbAt()
	w.ask.script = []string{"b"}
	_, err = appCmd(moveUpdate)(w.in)
	wantID(t, err, "argman.both_refused")
	if !pkgman.Strings_Contains(errman.Text(err), "needs fetchhost >= 0.5.0 (you have 0.2.0)") ||
		w.apps.Current() != "0.1.0" || w.dbAt() != before || w.installed(t) != "0.1.0 current" {
		t.Errorf("%q app %s db %s", errman.Text(err), w.apps.Current(), w.dbAt())
	}

	// version-switch b with no DB tag for that version.
	w = newWorld(t)
	w.publish(t, appRelease{version: "0.3.0"})
	before = w.dbAt()
	w.in.Value = "0.3.0"
	w.ask.script = []string{"b"}
	_, err = appCmd(moveSwitch)(w.in)
	wantID(t, err, "argman.both_refused")
	if !pkgman.Strings_Contains(errman.Text(err), `"v0.3.0"`) || w.apps.Current() != "0.1.0" || w.dbAt() != before || w.installed(t) != "0.1.0 current" {
		t.Errorf("%q app %s", errman.Text(err), w.apps.Current())
	}
	// a still works for that version.
	w.ask.script = []string{"a"}
	if _, err := appCmd(moveSwitch)(w.in); err != nil || w.apps.Current() != "0.3.0" {
		t.Errorf("a: %v", err)
	}
}

func TestBothDBStepFails(t *testing.T) {
	// The app switched, then the DB move was not made: the user said no to
	// losing an edited file.
	w := newWorld(t)
	w.moveDB(t, "v0.1.0")
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(w.dbDir, "alias.fhdb"), []byte("my change"), 0o644)
	kept := w.dbAt()
	w.in.Value = "0.2.0"
	w.ask.script, w.dbAsk.script = []string{"b"}, []string{"n"}
	_, err := appCmd(moveSwitch)(w.in)
	wantID(t, err, "argman.both_db_failed")
	want := "DB not changed: The app is now 0.2.0. The DB was kept at " + kept + ": you chose not to change it."
	if errman.Text(err) != want || w.apps.Current() != "0.2.0" || w.dbAt() != kept {
		t.Errorf("%q app %s db %s", errman.Text(err), w.apps.Current(), w.dbAt())
	}
	if !pkgman.Strings_HasPrefix(w.out.String(), "Switched the app from 0.1.0 to 0.2.0.\n") {
		t.Errorf("out %q", w.out.String())
	}

	// The same, stopped at the DB question.
	w = newWorld(t)
	w.moveDB(t, "v0.2.0")
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(w.dbDir, "alias.fhdb"), []byte("my change"), 0o644)
	kept = w.dbAt()
	w.ask.script = []string{"b"}
	_, err = appCmd(moveRollback)(w.in)
	wantID(t, err, "argman.both_db_failed")
	if !pkgman.Strings_HasPrefix(errman.Text(err), "DB not changed: The app is now 0.0.9. The DB was kept at "+kept+": ") || w.apps.Current() != "0.0.9" {
		t.Errorf("%q", errman.Text(err))
	}
}

func TestAlreadyNewest(t *testing.T) {
	// The newest release is the current version.
	w := newWorld(t)
	pkgman.OS_RemoveAll(pkgman.Path_filepath_Join(w.releases, "v0.2.0"))
	out, err := appCmd(moveUpdate)(w.in)
	if err != nil || out != "Already on the newest version (0.1.0)." || len(w.ask.asked) != 0 {
		t.Errorf("newest: %q %v %v", out, err, w.ask.asked)
	}
	// The newest release is older than the running version: no downgrade.
	pkgman.OS_RemoveAll(pkgman.Path_filepath_Join(w.releases, "v0.1.0"))
	w.freshApps()
	out, err = appCmd(moveUpdate)(w.in)
	if err != nil || out != "The newest release (0.0.9) is older than this version (0.1.0). Nothing was changed." ||
		len(w.ask.asked) != 0 || w.apps.Current() != "0.1.0" || w.installed(t) != "0.1.0 current" {
		t.Errorf("older: %q %v", out, err)
	}
	// A pre-release is never the newest.
	w.publish(t, appRelease{version: "0.3.0-rc.1"})
	w.freshApps()
	if out, _ := appCmd(moveUpdate)(w.in); !pkgman.Strings_HasPrefix(out, "The newest release (0.0.9)") {
		t.Errorf("pre-release: %q", out)
	}
	// version-switch to the current version, and version-switch may go down.
	w = newWorld(t)
	w.in.Value = "0.1.0"
	if out, err := appCmd(moveSwitch)(w.in); err != nil || out != "The app is already at version 0.1.0." || len(w.ask.asked) != 0 {
		t.Errorf("switch same: %q %v", out, err)
	}
	w.in.Value, w.ask.script = "v0.0.9", []string{"a"}
	if _, err := appCmd(moveSwitch)(w.in); err != nil || w.apps.Current() != "0.0.9" {
		t.Errorf("switch down: %v", err)
	}
}

const cleanupPrompt = "Cleanup will remove older versions: 0.0.7, 0.0.6\n" +
	"To get one back, run \"fh version-switch <version>\".\nRemove them? (Y/n)"

// With two older versions kept, update from 0.1.0 to 0.2.0 may remove 0.0.7
// and 0.0.6. The running 0.1.0 is one of the two, and 0.0.8 is the other.
func TestCleanup(t *testing.T) {
	const all, cleaned = "0.0.6 0.0.7 0.0.8 0.1.0 0.2.0 current", "0.0.8 0.1.0 0.2.0 current"
	const removed, kept = "Removed old versions: 0.0.7, 0.0.6.", "Kept old versions: 0.0.7, 0.0.6."
	setup := func(t *testing.T) *world {
		w := newWorld(t)
		for _, v := range []string{"0.0.6", "0.0.7", "0.0.8"} {
			w.installApp(t, v)
		}
		w.in.KeepPrevious = 2
		return w
	}
	for _, c := range []struct {
		name, choice, answer, installed, line string
	}{
		{"enter", "a", "", cleaned, removed},
		{"y", "a", "y", cleaned, removed},
		{"Yes", "a", "Yes", cleaned, removed},
		{"both", "b", "", cleaned, removed},
		{"n", "a", "n", all, kept},
		{"both n", "b", "N", all, kept},
		{"unclear", "a", "x", all, kept},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := setup(t)
			w.moveDB(t, "v0.1.0")
			w.ask.script = []string{c.choice, c.answer}
			out, err := appCmd(moveUpdate)(w.in)
			if err != nil {
				t.Fatal(err)
			}
			if len(w.ask.asked) != 2 || w.ask.asked[1] != cleanupPrompt {
				t.Errorf("asked %q", w.ask.asked)
			}
			if got := w.installed(t); got != c.installed || !pkgman.Strings_Contains(w.out.String()+out, "\n"+c.line+"\n") {
				t.Errorf("installed %q, out %q %q", got, w.out.String(), out)
			}
		})
	}

	// confirm_updates off cleans up without a question.
	w := setup(t)
	w.in.ConfirmUpdates = false
	out, err := appCmd(moveUpdate)(w.in)
	if err != nil || len(w.ask.asked) != 0 || w.installed(t) != cleaned || !pkgman.Strings_Contains(out, removed) {
		t.Errorf("no confirm: %q %v asked %v", out, err, w.ask.asked)
	}

	// Ctrl-C at the cleanup question, or no to a breaking move after it,
	// changes nothing.
	for _, script := range [][]string{{"a"}, {"a", "y", "n"}} {
		w = setup(t)
		w.publish(t, appRelease{version: "0.2.0", breaking: `{"breaking": true, "note": ""}`})
		before := w.installed(t)
		w.ask.script = script
		if _, err := appCmd(moveUpdate)(w.in); err == nil || w.apps.Current() != "0.1.0" || w.installed(t) != before {
			t.Errorf("%v: %v at %s, installed %s", script, err, w.apps.Current(), w.installed(t))
		}
	}

	// Not asked for the DB alone, when there is nothing to remove, or by the
	// commands that never clean up.
	for name, c := range map[string]struct {
		mv     appMove
		choice string
		keep   int
	}{
		"db only": {moveUpdate, "d", 2}, "nothing old": {moveUpdate, "a", 4},
		"switch": {moveSwitch, "a", 0}, "rollback": {moveRollback, "a", 0},
	} {
		w = setup(t)
		before := pkgman.Strings_Fields(w.installed(t))
		w.in.Value, w.in.KeepPrevious, w.ask.script = "0.2.0", c.keep, []string{c.choice}
		out, err := appCmd(c.mv)(w.in)
		if err != nil || len(w.ask.asked) != 1 || pkgman.Strings_Contains(out, "old versions") || len(pkgman.Strings_Fields(w.installed(t))) < len(before) {
			t.Errorf("%s: %q %v asked %v installed %s", name, out, err, w.ask.asked, w.installed(t))
		}
	}
}

func TestVersionRemove(t *testing.T) {
	const prompt = "Remove fetchhost 0.0.8? While it is available, \"fh version-switch 0.0.8\" gets it back. (y/n)"
	remove := handlers["version-remove"]
	setup := func(t *testing.T, value string, script ...string) *world {
		w := newWorld(t)
		w.installApp(t, "0.0.8")
		w.in.Value, w.ask.script = value, script
		return w
	}
	for _, value := range []string{"0.0.8", "v0.0.8"} {
		w := setup(t, value, "y")
		out, err := remove(w.in)
		if err != nil || out != "Removed fetchhost 0.0.8." || w.installed(t) != "0.1.0 current" || len(w.ask.asked) != 1 || w.ask.asked[0] != prompt {
			t.Errorf("%s: %q %v installed %s asked %q", value, out, err, w.installed(t), w.ask.asked)
		}
	}
	// Anything but y keeps it, and so does a run with no terminal.
	for _, answer := range []string{"n", "", "x"} {
		w := setup(t, "0.0.8", answer)
		_, err := remove(w.in)
		wantID(t, err, "argman.nothing_changed")
		if w.installed(t) != "0.0.8 0.1.0 current" {
			t.Errorf("%q removed it", answer)
		}
	}
	w := setup(t, "0.0.8")
	w.ask.err = models.NewAppError("tools.no_terminal", nil)
	_, err := remove(w.in)
	wantID(t, err, "argman.confirm_no_terminal")
	// confirm_updates off does not ask; with a bad user.conf it always does.
	w = setup(t, "0.0.8")
	w.in.ConfirmUpdates = false
	if _, err := remove(w.in); err != nil || len(w.ask.asked) != 0 || w.installed(t) != "0.1.0 current" {
		t.Errorf("no confirm: %v asked %v", err, w.ask.asked)
	}
	w = setup(t, "0.0.8", "y")
	w.in.ConfirmUpdates, w.in.UsersErr = false, models.NewAppError("userman.conf_invalid", nil).With("file", "/x/user.conf")
	if _, err := remove(w.in); err != nil || len(w.ask.asked) != 1 || !pkgman.Strings_Contains(w.out.String(), "asks before it changes anything") {
		t.Errorf("bad user.conf: %v asked %v", err, w.ask.asked)
	}

	// Refused before any question: the version in use, one that is not
	// installed, and things that are not versions.
	for value, id := range map[string]string{
		"0.1.0": "installman.in_use", "0.2.0": "installman.version_missing", "abc": "installman.bad_version",
		"current": "installman.bad_version", "..": "installman.bad_version", "../app/0.0.8": "installman.bad_version",
	} {
		w := setup(t, value, "y")
		_, err := remove(w.in)
		wantID(t, err, id)
		if len(w.ask.asked) != 0 || w.installed(t) != "0.0.8 0.1.0 current" {
			t.Errorf("%s: asked %v installed %s", value, w.ask.asked, w.installed(t))
		}
	}
	// The running version stays, also when it is not the current one.
	w = setup(t, "0.1.0", "y")
	if err := tools.ReplaceSymlink(pkgman.Path_filepath_Join(w.apps.Root, "app", "current"), "0.0.8"); err != nil {
		t.Fatal(err)
	}
	_, err = remove(w.in)
	wantID(t, err, "installman.in_use")

	if _, err := remove(HandlerInput{}); err == nil || err.ID != "errman.internal" {
		t.Errorf("no apps: %v", err)
	}
	_, err = remove(HandlerInput{Ctx: ctx(), Apps: &installman.Manager{}, Ask: w.ask, Value: "0.0.8"})
	wantID(t, err, "installman.not_installed")
}

func TestBreakingQuestion(t *testing.T) {
	const breaking = `{"breaking": true, "note": "the conf layout changed"}`
	const prompt = "What breaks: the conf layout changed\nVersion 0.2.0 is marked as a breaking move. Continue? (y/n)"
	for _, c := range []struct {
		name    string
		confirm bool
		script  []string
		moved   bool
		id      string
	}{
		{"a then y", true, []string{"a", "y"}, true, ""},
		{"b then y", true, []string{"b", "y"}, true, ""},
		{"a then n", true, []string{"a", "n"}, false, "argman.nothing_changed"},
		{"a then empty", true, []string{"a", ""}, false, "argman.nothing_changed"},
		{"a then yes", true, []string{"a", "yes"}, false, "argman.nothing_changed"},
		{"b then n", true, []string{"b", "n"}, false, "argman.nothing_changed"},
		{"no confirm, y", false, []string{"y"}, true, ""},
		{"no confirm, n", false, []string{"n"}, false, "argman.nothing_changed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			w.publish(t, appRelease{version: "0.2.0", breaking: breaking})
			w.moveDB(t, "v0.1.0")
			before := w.dbAt()
			w.in.ConfirmUpdates, w.ask.script = c.confirm, c.script
			_, err := appCmd(moveUpdate)(w.in)
			asked := w.ask.asked[len(w.ask.asked)-1]
			if asked != prompt || len(w.ask.asked) != len(c.script) {
				t.Errorf("asked %q", w.ask.asked)
			}
			if c.moved != (w.apps.Current() == "0.2.0") || (c.id == "") != (err == nil) || err != nil && err.ID != c.id {
				t.Errorf("app %s err %v", w.apps.Current(), err)
			}
			if !c.moved && (w.dbAt() != before || w.installed(t) != "0.1.0 current") {
				t.Errorf("changed: db %s installed %s", w.dbAt(), w.installed(t))
			}
		})
	}
	// d never asks it.
	w := newWorld(t)
	w.publish(t, appRelease{version: "0.2.0", breaking: breaking})
	w.ask.script = []string{"d"}
	if _, err := appCmd(moveUpdate)(w.in); err != nil || len(w.ask.asked) != 1 {
		t.Errorf("d: %v %v", err, w.ask.asked)
	}
	// No terminal cancels, even with confirm_updates off.
	w.in.ConfirmUpdates = false
	w.ask.err = models.NewAppError("tools.no_terminal", nil)
	_, err := appCmd(moveUpdate)(w.in)
	wantID(t, err, "argman.breaking_no_terminal")
	if errman.Text(err) != `Nothing was changed. A breaking move needs a terminal to confirm, even with "confirm_updates": false.` || w.apps.Current() != "0.1.0" {
		t.Errorf("%q", errman.Text(err))
	}
	// A breaking mark with no note.
	w = newWorld(t)
	w.publish(t, appRelease{version: "0.2.0", breaking: `{"breaking": true, "note": ""}`})
	w.in.ConfirmUpdates, w.ask.script = false, []string{"n"}
	appCmd(moveUpdate)(w.in)
	if len(w.ask.asked) != 1 || w.ask.asked[0] != "Version 0.2.0 is marked as a breaking move. Continue? (y/n)" {
		t.Errorf("asked %q", w.ask.asked)
	}
}

// A breaking version that a move passes over is shown, in both directions.
func TestBreakingInBetween(t *testing.T) {
	w := newWorld(t)
	w.publish(t, appRelease{version: "0.2.0", breaking: `{"breaking": true, "note": "the conf layout changed"}`})
	w.publish(t, appRelease{version: "0.3.0"})
	w.publish(t, appRelease{version: "0.4.0", breaking: `{"breaking": true, "note": ""}`})
	w.in.ConfirmUpdates = false
	const list = "  0.2.0, breaking: the conf layout changed\n"
	step := func(mv appMove, value, answer, want, at string) {
		t.Helper()
		w.in.Value = value
		w.ask.asked, w.ask.script = nil, []string{answer}
		appCmd(mv)(w.in)
		if got := pkgman.Strings_Join(w.ask.asked, "|"); got != want || w.apps.Current() != at {
			t.Errorf("%s %s: asked %q, now at %s", mv.name, value, got, w.apps.Current())
		}
	}
	up := "This move passes:\n" + list + "Continue? (y/n)"
	step(moveSwitch, "0.3.0", "n", up, "0.1.0")
	step(moveSwitch, "0.3.0", "y", up, "0.3.0")
	step(moveSwitch, "0.1.0", "n", "Going back to 0.1.0 undoes:\n"+list+"Continue? (y/n)", "0.3.0")
	step(moveSwitch, "0.1.0", "y", "Going back to 0.1.0 undoes:\n"+list+"Continue? (y/n)", "0.1.0")
	step(moveUpdate, "", "y", "This move passes:\n"+list+"  0.4.0, breaking\nContinue? (y/n)", "0.4.0")

	// One in between that cannot be read is shown too.
	w = newWorld(t)
	w.publish(t, appRelease{version: "0.2.0"})
	w.publish(t, appRelease{version: "0.3.0"})
	pkgman.OS_Remove(pkgman.Path_filepath_Join(w.releases, "v0.2.0", models.AppSumsSigFile))
	w.in.ConfirmUpdates = false
	step(moveUpdate, "", "n", "This move passes:\n  0.2.0, may be breaking (it could not be checked)\nContinue? (y/n)", "0.1.0")
}

// Offline, a move between installed versions still works, and says that not
// every version in between could be checked.
func TestBreakingOffline(t *testing.T) {
	w := newWorld(t)
	w.installApp(t, "0.0.9")
	w.apps.Source = installman.LocalReleases{Dir: "/nonexistent"}
	var out pkgman.Strings_Builder
	w.in.ConfirmUpdates, w.in.Out = false, &out
	if _, err := appCmd(moveRollback)(w.in); err != nil || w.apps.Current() != "0.0.9" || len(w.ask.asked) != 0 {
		t.Errorf("%v at %s asked %v", err, w.apps.Current(), w.ask.asked)
	}
	if !pkgman.Strings_Contains(out.String(), "The list of releases could not be read, so only installed versions were checked for breaking changes.") {
		t.Errorf("printed %q", out.String())
	}
}

// A user.conf that cannot be used must not block the way to another version.
// confirm_updates is then unknown, so the question is always asked.
func TestAppMoveBadUserConf(t *testing.T) {
	for _, c := range []struct {
		mv        appMove
		value, to string
	}{
		{moveUpdate, "", "0.2.0"},
		{moveSwitch, "0.2.0", "0.2.0"},
		{moveRollback, "", "0.0.9"},
	} {
		for _, answer := range []string{"a", "n"} {
			w := newWorld(t)
			w.publish(t, appRelease{version: "0.2.0"})
			var out pkgman.Strings_Builder
			w.in.Value, w.in.Out, w.in.ConfirmUpdates = c.value, &out, false
			w.in.UsersErr = models.NewAppError("userman.conf_invalid", nil).With("file", "/x/user.conf")
			w.ask.script = []string{answer}
			_, err := appCmd(c.mv)(w.in)
			want := c.to
			if answer == "n" {
				want = "0.1.0"
				wantID(t, err, "argman.nothing_changed")
			} else if err != nil {
				t.Errorf("%s: %v", c.mv.name, err)
			}
			if w.apps.Current() != want || len(w.ask.asked) != 1 {
				t.Errorf("%s %s: at %s, asked %v", c.mv.name, answer, w.apps.Current(), w.ask.asked)
			}
			if !pkgman.Strings_Contains(out.String(), `The file "/x/user.conf" could not be read as settings`) ||
				!pkgman.Strings_Contains(out.String(), "so this command asks before it changes anything") {
				t.Errorf("%s printed %q", c.mv.name, out.String())
			}
		}
	}
}

func TestAppMoveErrors(t *testing.T) {
	w := newWorld(t)
	for name, in := range map[string]HandlerInput{
		"no apps": {Ctx: ctx(), DBRepo: w.in.DBRepo, DBRepoFor: w.db, Ask: w.ask},
		"no db":   {Ctx: ctx(), Apps: w.apps, DBRepoFor: w.db, Ask: w.ask},
		"no for":  {Ctx: ctx(), Apps: w.apps, DBRepo: w.in.DBRepo, Ask: w.ask},
		"no ask":  {Ctx: ctx(), Apps: w.apps, DBRepo: w.in.DBRepo, DBRepoFor: w.db},
	} {
		_, err := appCmd(moveUpdate)(in)
		if err == nil || err.ID != "errman.internal" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := runVersionList(HandlerInput{}); err == nil || err.ID != "errman.internal" {
		t.Errorf("version-list: %v", err)
	}

	// A development run has no install folder.
	in := w.in
	in.Apps = &installman.Manager{}
	_, err := appCmd(moveUpdate)(in)
	wantID(t, err, "installman.not_installed")

	// Versions that cannot be used.
	for value, id := range map[string]string{"abc": "installman.bad_version", "9.9.9": "installman.not_found", "": "installman.bad_version"} {
		in := w.in
		in.Value = value
		_, err := appCmd(moveSwitch)(in)
		wantID(t, err, id)
	}
	// No releases folder.
	in = w.in
	in.Apps = &installman.Manager{Root: w.apps.Root, Running: "0.1.0", Source: installman.LocalReleases{Dir: "/nonexistent"}, GOOS: "linux", GOARCH: "amd64"}
	_, err = appCmd(moveUpdate)(in)
	wantID(t, err, "tools.file_read")
	// Nothing older to roll back to.
	w2 := newWorld(t)
	pkgman.OS_RemoveAll(pkgman.Path_filepath_Join(w2.releases, "v0.0.9"))
	_, err = appCmd(moveRollback)(w2.in)
	wantID(t, err, "installman.no_older")

	// A tampered release is not installed, and nothing changes.
	w3 := newWorld(t)
	w3.publish(t, appRelease{version: "0.2.0", tamper: true})
	before := w3.dbAt()
	w3.ask.script = []string{"b"}
	_, err = appCmd(moveUpdate)(w3.in)
	if err == nil || w3.apps.Current() != "0.1.0" || w3.dbAt() != before || w3.installed(t) != "0.1.0 current" {
		t.Errorf("tampered: %v app %s installed %s", err, w3.apps.Current(), w3.installed(t))
	}
}

func TestDBOnlyFails(t *testing.T) {
	// d runs the DB command as it is: offline, it fails and keeps the DB.
	w := newWorld(t)
	w.moveDB(t, "v0.1.0")
	before := w.dbAt()
	pkgman.OS_Rename(w.srcDir, w.srcDir+".away")
	defer pkgman.OS_Rename(w.srcDir+".away", w.srcDir)
	w.ask.script = []string{"d"}
	_, err := appCmd(moveUpdate)(w.in)
	wantID(t, err, "gitman.fetch_failed")
	if w.dbAt() != before || w.apps.Current() != "0.1.0" {
		t.Error("changed")
	}
	// Rollback has no network step, so it still works.
	w.ask.script = []string{"d"}
	if out, err := appCmd(moveRollback)(w.in); err != nil || !pkgman.Strings_HasPrefix(w.dbAt(), "v0.0.9 ") {
		t.Errorf("rollback offline: %q %v", out, err)
	}
}

func TestVersionList(t *testing.T) {
	w := newWorld(t)
	w.publish(t, appRelease{version: "0.3.0", breaking: `{"breaking": true, "note": "the conf layout changed"}`})
	w.publish(t, appRelease{version: "0.4.0-rc.1"})
	out, err := runVersionList(w.in)
	want := []string{
		"0.4.0-rc.1   available, pre-release",
		"0.3.0        available, breaking: the conf layout changed",
		"0.2.0        available",
		"0.1.0        installed, current",
		"0.0.9        available",
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range want {
		if !pkgman.Strings_Contains(out, line) {
			t.Errorf("missing %q in:\n%s", line, out)
		}
	}
	if len(w.ask.asked) != 0 || len(w.dbAsk.asked) != 0 {
		t.Error("version-list asked")
	}
	h, _ := FindInternal("version-list")
	if run, _ := h.Handler(); run == nil {
		t.Error("no handler")
	}
}
