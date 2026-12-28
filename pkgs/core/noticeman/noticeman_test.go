package noticeman

import (
	"testing"

	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// world is a Checker with counted, fake answers.
type world struct {
	c       *Checker
	now     pkgman.Time_Time
	app     string // newest published app version
	appErr  *models.AppError
	db      *models.DBUpdate
	checks  int
	fetches int
	logged  []string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{now: pkgman.Time_Unix(1780315200, 0)}
	w.c = &Checker{
		File:       pkgman.Path_filepath_Join(t.TempDir(), "updates.json"),
		Mode:       0o600,
		Timeout:    pkgman.Time_Second,
		Now:        func() pkgman.Time_Time { return w.now },
		Log:        func(line string) { w.logged = append(w.logged, line) },
		CurrentApp: func() string { return "0.1.0" },
		NewestApp: func(pkgman.Context_Context) (string, *models.AppError) {
			w.checks++
			return w.app, w.appErr
		},
		FetchDB: func(pkgman.Context_Context) *models.AppError { w.fetches++; return nil },
		NewerDB: func() (models.DBUpdate, bool) {
			if w.db == nil {
				return models.DBUpdate{}, false
			}
			return *w.db, true
		},
	}
	return w
}

func ctx() pkgman.Context_Context { return pkgman.Context_Background() }

func (w *world) nextDay() { w.now = w.now.Add(24 * pkgman.Time_Hour) }

func (w *world) want(t *testing.T, step string, checks int, logged ...string) {
	t.Helper()
	if w.checks != checks || w.fetches != checks {
		t.Errorf("%s: %d app checks, %d DB checks, want %d", step, w.checks, w.fetches, checks)
	}
	if got, want := pkgman.Strings_Join(w.logged, "\n"), pkgman.Strings_Join(logged, "\n"); got != want {
		t.Errorf("%s: logged\n%s\nwant\n%s", step, got, want)
	}
}

func TestOnceADay(t *testing.T) {
	const appLine = "App update available: 0.2.0 (current 0.1.0). Run: fh update"
	const dbLine = "DB update available: v0.1.1 (current v0.1.0). Run: fh db-update"
	w := newWorld(t)
	w.app, w.db = "0.2.0", &models.DBUpdate{Version: "v0.1.1", Current: "v0.1.0"}

	w.c.Daily(ctx())
	w.want(t, "first run", 1, appLine, dbLine)
	w.c.Daily(ctx())
	w.now = w.now.Add(pkgman.Time_Minute)
	w.c.Daily(ctx())
	w.want(t, "same day", 1, appLine, dbLine)
	w.nextDay()
	w.c.Daily(ctx())
	w.want(t, "next day", 2, appLine, dbLine, appLine, dbLine)
	// A clock that was set back is another day, not a check that never comes.
	w.now = w.now.Add(-240 * pkgman.Time_Hour)
	w.c.Daily(ctx())
	if w.checks != 3 {
		t.Errorf("clock set back: %d checks", w.checks)
	}
	info, err := pkgman.OS_Stat(w.c.File)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("state file: %v %v", info, err)
	}
}

func TestNothingNew(t *testing.T) {
	w := newWorld(t)
	for _, v := range []string{"0.1.0", "0.0.9", "", "bad\x1b[31m"} {
		w.app = v
		w.nextDay()
		w.c.Daily(ctx())
		if app, db := w.c.Updates(); app != nil || db != nil || len(w.logged) != 0 {
			t.Errorf("%q: %v %v logged %v", v, app, db, w.logged)
		}
	}
}

// One failed attempt is silent, is not repeated that day, and keeps what
// was known.
func TestFailedCheck(t *testing.T) {
	w := newWorld(t)
	w.app = "0.2.0"
	w.c.Daily(ctx())
	w.nextDay()
	w.app, w.appErr, w.logged = "", models.NewAppError("installman.download_failed", nil), nil
	w.c.Daily(ctx())
	w.c.Daily(ctx())
	w.want(t, "offline", 2, "App update available: 0.2.0 (current 0.1.0). Run: fh update")
	if app, _ := w.c.Updates(); app == nil || app.Version != "0.2.0" || app.Current != "0.1.0" {
		t.Errorf("forgot the known version: %+v", app)
	}
	w.nextDay()
	w.app, w.appErr = "0.3.0", nil
	w.c.Daily(ctx())
	if app, _ := w.c.Updates(); w.checks != 3 || app == nil || app.Version != "0.3.0" {
		t.Errorf("next day: %d %+v", w.checks, app)
	}
}

// The notice goes away as soon as the update is done, without a new check.
func TestAfterUpdate(t *testing.T) {
	w := newWorld(t)
	w.app = "0.2.0"
	w.c.Daily(ctx())
	w.c.CurrentApp = func() string { return "0.2.0" }
	if app, _ := w.c.Updates(); app != nil {
		t.Errorf("still shown: %+v", app)
	}
	// A dev version comes before its release.
	w.c.CurrentApp = func() string { return "0.2.0-dev.3" }
	if app, _ := w.c.Updates(); app == nil {
		t.Error("a dev version is not told about its release")
	}
}

func TestSlowCheckStops(t *testing.T) {
	w := newWorld(t)
	w.c.Timeout = 50 * pkgman.Time_Millisecond
	w.c.NewestApp = func(ctx pkgman.Context_Context) (string, *models.AppError) {
		<-ctx.Done()
		return "", models.NewAppError("installman.download_failed", nil)
	}
	start := pkgman.Time_Now()
	w.c.Daily(ctx())
	if took := pkgman.Time_Since(start); took > 5*pkgman.Time_Second {
		t.Errorf("took %s", took)
	}
}

// Nothing about the check may stop a run.
func TestNeverBreaksARun(t *testing.T) {
	w := newWorld(t)
	w.c.FetchDB = func(pkgman.Context_Context) *models.AppError { panic("boom") }
	w.c.NewerDB = func() (models.DBUpdate, bool) { panic("boom") }
	w.c.Daily(ctx())
	w.c.Updates()

	// A damaged state file is replaced.
	w = newWorld(t)
	pkgman.OS_WriteFile(w.c.File, []byte("{bad"), 0o600)
	w.c.Daily(ctx())
	w.c.Daily(ctx())
	w.want(t, "damaged file", 1)

	// When the day cannot be saved there is no check, or every run would do one.
	w = newWorld(t)
	w.c.File = pkgman.Path_filepath_Join(t.TempDir(), "missing", "updates.json")
	w.c.Daily(ctx())
	w.want(t, "cannot save", 0)
}

// The log has its own day.
func TestLogDay(t *testing.T) {
	w := newWorld(t)
	w.app = "0.2.0"
	w.c.Daily(ctx())
	s := w.c.load()
	s.LastLog = s.LastLog.Add(-24 * pkgman.Time_Hour)
	if !w.c.save(s) {
		t.Fatal("save")
	}
	w.logged = nil
	w.c.Daily(ctx())
	w.c.Daily(ctx())
	w.want(t, "log due only", 1, "App update available: 0.2.0 (current 0.1.0). Run: fh update")
}

func TestLogNeedsNewerApp(t *testing.T) {
	w := newWorld(t)
	w.db = &models.DBUpdate{Version: "v0.2.0", Current: "v0.1.0", NeedsApp: "0.2.0"}
	w.c.Daily(ctx())
	w.want(t, "needs app", 1, "DB update available: v0.2.0 (current v0.1.0). Needs fetchhost 0.2.0 or newer. Run: fh update")
}

// Turned off, there is no check, no log line, no file and no notice, even
// when an update is already known.
func TestOff(t *testing.T) {
	w := newWorld(t)
	w.app, w.db = "0.2.0", &models.DBUpdate{Version: "v0.1.1", Current: "v0.1.0"}
	w.c.Off = true
	w.c.Daily(ctx())
	w.want(t, "off", 0)
	if _, err := pkgman.OS_Stat(w.c.File); err == nil {
		t.Error("the state file was written")
	}
	w.c.Off = false
	w.c.Daily(ctx())
	if app, db := w.c.Updates(); w.checks != 1 || app == nil || db == nil {
		t.Errorf("turned on: %d checks, %v %v", w.checks, app, db)
	}
	w.c.Off = true
	if app, db := w.c.Updates(); app != nil || db != nil {
		t.Errorf("turned off again: %v %v", app, db)
	}
}
