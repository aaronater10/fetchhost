package gitman

import (
	"testing"

	"fetchhost/pkgs/core/models"
)

func TestCheck(t *testing.T) {
	e := newEnv(t)
	one := e.src.release(t, "0.1.0")
	two := e.src.release(t, "0.2.0")
	e.install(t)
	newer := e.src.commit(t, sign(t, dbFiles("0.3.0", "0.5.0", 1), "0.3.0", e.src.key), "v0.3.0")
	// A Check may fetch refs into .git; nothing else may change.
	before := e.state(t) + workSnapshot(t, e.dbDir)

	// Update: the new tip needs a newer fetchhost than this one...
	_, err := e.m.Check(ctx(), MoveUpdate, "")
	wantID(t, err, "gitman.needs_newer")
	if err.Args["needed"] != "0.5.0" || err.Args["current"] != "0.1.0" {
		t.Errorf("args %v", err.Args)
	}
	// ...but suits the one being moved to.
	e.m.AppVersion = "0.5.0"
	if rev, err := e.m.Check(ctx(), MoveUpdate, ""); err != nil || rev.Hash != newer {
		t.Errorf("0.5.0: %+v %v", rev, err)
	}
	e.m.AppVersion = "0.1.0"

	// Rollback and Switch.
	if rev, err := e.m.Check(ctx(), MoveRollback, ""); err != nil || rev.Hash != one {
		t.Errorf("rollback: %+v %v", rev, err)
	}
	for _, spec := range []string{"v0.1.0", " " + one[:6] + " ", two} {
		if _, err := e.m.Check(ctx(), MoveSwitch, spec); err != nil {
			t.Errorf("switch %q: %v", spec, err)
		}
	}
	_, err = e.m.Check(ctx(), MoveSwitch, "v0.3.0")
	wantID(t, err, "gitman.needs_newer")
	_, err = e.m.Check(ctx(), MoveSwitch, "v9.9.9")
	wantID(t, err, "gitman.rev_not_found")

	// An app that is too new for the old DB.
	e.m.Schema = models.SchemaRange{Min: 2, Max: 2}
	_, err = e.m.Check(ctx(), MoveRollback, "")
	wantID(t, err, "gitman.needs_older")
	e.m.Schema = models.SchemaRange{Min: 1, Max: 1}

	if e.state(t)+workSnapshot(t, e.dbDir) != before {
		t.Error("Check changed the DB")
	}
	if len(e.ask.asked) != 0 || e.out.Len() != 0 {
		t.Error("Check asked or printed")
	}
}

func TestCheckOffline(t *testing.T) {
	e := newEnv(t)
	one := e.src.release(t, "0.1.0")
	e.src.release(t, "0.2.0")
	e.install(t)
	e.src.offline(t)
	_, err := e.m.Check(ctx(), MoveUpdate, "")
	wantID(t, err, "gitman.fetch_failed")
	if rev, err := e.m.Check(ctx(), MoveSwitch, "v0.1.0"); err != nil || rev.Hash != one {
		t.Errorf("switch from the local copy: %v", err)
	}
	_, err = e.m.Check(ctx(), MoveSwitch, "v9.9.9")
	wantID(t, err, "gitman.fetch_failed")
	if rev, err := e.m.Check(ctx(), MoveRollback, ""); err != nil || rev.Hash != one {
		t.Errorf("rollback: %v", err)
	}
}

func TestCheckWithoutDB(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	e.repo.Ensure(ctx())
	_, err := e.m.Check(ctx(), MoveUpdate, "")
	wantID(t, err, "gitman.no_db")
	e2 := newEnv(t)
	_, err = e2.m.Check(ctx(), MoveUpdate, "")
	wantID(t, err, "gitman.no_db")
	if exists(e2.dbDir) {
		t.Error("Check made a DB folder")
	}
}

func TestCurrentAndCompat(t *testing.T) {
	e := newEnv(t)
	if e.m.Current() != "" || e.m.CompatText() != `There is no database yet. Run "fh db-update" to get one.` {
		t.Error("no DB")
	}
	one := e.src.release(t, "0.1.0")
	e.install(t)
	if e.m.Current() != "v0.1.0 ("+one[:7]+")" {
		t.Errorf("current %q", e.m.Current())
	}
	if got := e.m.CompatText(); got != "The database v0.1.0 ("+one[:7]+") works with fetchhost 0.1.0." {
		t.Errorf("fits: %q", got)
	}
	e.m.Schema = models.SchemaRange{Min: 2, Max: 2}
	e.m.AppVersion = "0.4.0"
	want := "The database v0.1.0 (" + one[:7] + ") does not work with fetchhost 0.4.0 (too old for this fetchhost). " +
		`Run "fh db-list" to see the versions it can read, then "fh db-switch <tag>".`
	if got := e.m.CompatText(); got != want {
		t.Errorf("too old: %q", got)
	}
}
