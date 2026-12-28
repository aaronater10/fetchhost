// Package noticeman looks for app and DB updates once a day, so the user can
// be told about them. It only looks: nothing is ever updated from here.
package noticeman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// Checker does the daily check. The lookups are passed in by main.
type Checker struct {
	Off     bool   // the user turned it off: never look, log or show
	File    string // where the days are kept
	Mode    pkgman.IO_fs_FileMode
	Timeout pkgman.Time_Duration // for the whole online check
	Now     func() pkgman.Time_Time
	Log     func(line string) // writes to the log file only

	CurrentApp func() string // "" when the app cannot be updated (a development run)
	NewestApp  func(ctx pkgman.Context_Context) (string, *models.AppError)
	FetchDB    func(ctx pkgman.Context_Context) *models.AppError
	NewerDB    func() (models.DBUpdate, bool) // from the local copy, no network
}

// state is the file kept in the user folder.
type state struct {
	LastCheck pkgman.Time_Time `json:"last_check"`
	LastLog   pkgman.Time_Time `json:"last_log"`
	NewestApp string           `json:"newest_app"`
}

// Daily looks online on the first run of a day and logs what is available.
// There is one attempt a day. A failure is silent and never stops a run.
func (c *Checker) Daily(ctx pkgman.Context_Context) {
	if c.Off {
		return
	}
	defer func() { _ = recover() }()
	now, s := c.Now(), c.load()
	check, log := !sameDay(s.LastCheck, now), !sameDay(s.LastLog, now)
	if !check && !log {
		return
	}
	// The day is saved first, so other runs started now do not check as well.
	if check {
		s.LastCheck = now
	}
	s.LastLog = now
	if !c.save(s) {
		return
	}
	if check {
		if v := c.lookOnline(ctx); v != "" && v != s.NewestApp {
			s.NewestApp = v
			c.save(s)
		}
	}
	app, db := c.Updates()
	if app != nil {
		c.Log("App update available: " + app.Version + " (current " + app.Current + "). Run: fh update")
	}
	if db != nil {
		run := "Run: fh db-update"
		if db.NeedsApp != "" {
			run = "Needs fetchhost " + db.NeedsApp + " or newer. Run: fh update"
		}
		c.Log("DB update available: " + db.Version + " (current " + db.Current + "). " + run)
	}
}

// lookOnline checks the app and the DB at the same time. It returns the newest
// app version, or "" when it could not be read.
func (c *Checker) lookOnline(ctx pkgman.Context_Context) string {
	ctx, cancel := pkgman.Context_WithTimeout(ctx, c.Timeout)
	defer cancel()
	var wg pkgman.Sync_WaitGroup
	var newest string
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer func() { _ = recover() }()
		if v, err := c.NewestApp(ctx); err == nil {
			newest = v
		}
	}()
	go func() {
		defer wg.Done()
		defer func() { _ = recover() }()
		c.FetchDB(ctx)
	}()
	wg.Wait()
	return newest
}

// Updates says what is available, from what the last check found. It uses no
// network, and compares with the versions in use now.
func (c *Checker) Updates() (app *models.AppUpdate, db *models.DBUpdate) {
	if c.Off {
		return nil, nil
	}
	defer func() { _ = recover() }()
	current, newest := "v"+c.CurrentApp(), "v"+c.load().NewestApp
	if pkgman.Semver_IsValid(current) && pkgman.Semver_IsValid(newest) && pkgman.Semver_Compare(newest, current) > 0 {
		app = &models.AppUpdate{Version: newest[1:], Current: current[1:]}
	}
	if u, ok := c.NewerDB(); ok {
		db = &u
	}
	return app, db
}

// load reads the state file. A missing or damaged file counts as never checked.
func (c *Checker) load() state {
	var s state
	data, err := pkgman.OS_ReadFile(c.File)
	if err != nil || pkgman.JSON_Unmarshal(data, &s) != nil {
		return state{}
	}
	return s
}

func (c *Checker) save(s state) bool {
	data, err := pkgman.JSON_MarshalIndent(s, "", "    ")
	return err == nil && tools.WriteFileAtomic(c.File, append(data, '\n'), c.Mode) == nil
}

func sameDay(a, b pkgman.Time_Time) bool {
	const day = "2006-01-02"
	return a.Local().Format(day) == b.Local().Format(day)
}
