package gitman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestList(t *testing.T) {
	e := newEnv(t)
	one := e.src.release(t, "0.1.0")
	two := e.src.release(t, "0.2.0")
	e.install(t)
	newer := e.src.commit(t, sign(t, dbFiles("0.3.0", "0.5.0", 1), "0.3.0", e.src.key), "v0.3.0")

	out, err := e.m.List(ctx())
	want := "TAG      COMMIT    STATE\n" +
		"v0.3.0   " + newer[:7] + "   needs fetchhost >= 0.5.0\n" +
		"v0.2.0   " + two[:7] + "   current, readable\n" +
		"v0.1.0   " + one[:7] + "   readable\n" +
		"Switch with: fh db-switch <tag>"
	if err != nil || out != want {
		t.Fatalf("list:\n%s\nwant:\n%s\n%v", out, want, err)
	}
	if e.out.Len() != 0 {
		t.Errorf("printed %q", e.out.String())
	}

	// An untagged commit is named.
	e.m.Switch(ctx(), e.src.commit(t, sign(t, dbFiles("0.2.1", "0.1.0", 1), "0.2.1", e.src.key), ""))
	e.out.Reset()
	out, _ = e.m.List(ctx())
	if !pkgman.Strings_HasSuffix(out, "\nThe current database ("+e.head(t).Short+") has no release tag.") ||
		pkgman.Strings_Contains(out, "current,") {
		t.Errorf("untagged:\n%s", out)
	}

	// Offline the local copy is listed, with a note.
	e.src.offline(t)
	out2, err := e.m.List(ctx())
	if err != nil || out2 != out || !pkgman.Strings_HasPrefix(e.out.String(), "Could not check for new database versions (") ||
		!pkgman.Strings_HasSuffix(e.out.String(), "), so the local copy is listed.\n") {
		t.Errorf("offline: %v %q", err, e.out.String())
	}
}

func TestListEdges(t *testing.T) {
	// Only an untagged commit.
	e := newEnv(t)
	c := e.src.commit(t, sign(t, dbFiles("0.1.0", "0.1.0", 1), "0.1.0", e.src.key), "")
	e.repo.Ensure(ctx())
	if _, err := e.m.Switch(ctx(), c); err != nil {
		t.Fatal(err)
	}
	out, err := e.m.List(ctx())
	if err != nil || out != "No database release tags yet.\nThe current database ("+c[:7]+") has no release tag." {
		t.Errorf("no tags: %q %v", out, err)
	}

	// Cloned but not checked out: nothing is current.
	e2 := newEnv(t)
	e2.src.release(t, "0.1.0")
	e2.repo.Ensure(ctx())
	out, err = e2.m.List(ctx())
	if err != nil || pkgman.Strings_Contains(out, "current") || pkgman.Strings_Contains(out, "no release tag") {
		t.Errorf("fresh: %q %v", out, err)
	}

	// No DB and offline: the fetch error.
	e3 := newEnv(t)
	e3.src.release(t, "0.1.0")
	e3.repo.Ensure(ctx())
	pkgman.OS_RemoveAll(e3.dbDir)
	_, err = e3.m.List(ctx())
	wantID(t, err, "gitman.no_db")
}

func TestVersion(t *testing.T) {
	e := newEnv(t)
	_, err := e.m.Version()
	wantID(t, err, "gitman.no_db")
	one := e.src.release(t, "0.1.0")
	e.install(t)

	out, err := e.m.Version()
	want := "DB version:    v0.1.0\nCommit:        " + one[:7] + "\nReadable:      yes\nSigned record: ok"
	if err != nil || out != want {
		t.Fatalf("version:\n%s\n%v", out, err)
	}
	if pkgman.Strings_Contains(out, e.src.key.pub) {
		t.Error("the key was printed")
	}

	e.m.CheckRecord = false
	if out, _ := e.m.Version(); !pkgman.Strings_HasSuffix(out, "Signed record: not checked (development run)") {
		t.Errorf("dev: %q", out)
	}
	e.m.CheckRecord = true
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(e.dbDir, "alias.fhdb"), []byte("my change"), 0o644)
	if out, _ := e.m.Version(); !pkgman.Strings_Contains(out, "Signed record: FAILED: ") || !pkgman.Strings_Contains(out, "alias.fhdb") {
		t.Errorf("failed record: %q", out)
	}
	e.m.Schema = models.SchemaRange{Min: 2, Max: 2}
	e.repo.Checkout(one, false)
	if out, _ := e.m.Version(); !pkgman.Strings_Contains(out, "Readable:      no, too old for this fetchhost") {
		t.Errorf("not readable: %q", out)
	}

	// No tag.
	e.m.Schema = models.SchemaRange{Min: 1, Max: 1}
	e.m.Switch(ctx(), e.src.commit(t, sign(t, dbFiles("0.1.1", "0.1.0", 1), "0.1.1", e.src.key), ""))
	if out, _ := e.m.Version(); !pkgman.Strings_HasPrefix(out, "DB version:    none\n") {
		t.Errorf("no tag: %q", out)
	}
}

func TestStatusText(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	two := e.src.release(t, "0.2.0")
	e.install(t)

	out, err := e.m.StatusText(ctx())
	want := "DB version:     v0.2.0 (" + two[:7] + ")\n" +
		"Newest release: v0.2.0 (" + two[:7] + ")\n" +
		"Position:       on the mainline, at the newest release\n" +
		"Edited files:   none\n" +
		"Readable:       yes\n" +
		"Signed record:  ok"
	if err != nil || out != want {
		t.Fatalf("status:\n%s\n%v", out, err)
	}

	// A merge that is not signed yet is not counted.
	e.src.merge(t, "0.3.0")
	if out, _ := e.m.StatusText(ctx()); out != want {
		t.Errorf("merge waiting:\n%s", out)
	}
	e.src.release(t, "0.3.0")
	e.src.merge(t, "0.4.0")
	e.src.release(t, "0.4.0")
	if out, _ := e.m.StatusText(ctx()); !pkgman.Strings_Contains(out, "Position:       on the mainline, 2 newer releases available\n") {
		t.Errorf("behind: %q", out)
	}
	e.m.Rollback(ctx())
	if out, _ := e.m.StatusText(ctx()); !pkgman.Strings_Contains(out, "detached (after db-rollback or db-switch), 3 newer releases available") {
		t.Errorf("detached: %q", out)
	}
	e.m.Update(ctx())
	e.m.Rollback(ctx())
	if out, _ := e.m.StatusText(ctx()); !pkgman.Strings_Contains(out, "detached (after db-rollback or db-switch), 1 newer release available") {
		t.Errorf("one behind: %q", out)
	}

	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(e.dbDir, "fetchhost.fhdb"), []byte("my change"), 0o644)
	if out, _ := e.m.StatusText(ctx()); !pkgman.Strings_Contains(out, `Edited files:   "fetchhost.fhdb" (run "fh db-update" to restore)`) {
		t.Errorf("edited: %q", out)
	}

	// Offline: the local state with a note.
	e.src.offline(t)
	out, err = e.m.StatusText(ctx())
	if err != nil || !pkgman.Strings_Contains(out, "1 newer release available (could not check for newer: ") {
		t.Errorf("offline: %q %v", out, err)
	}
	if pkgman.Strings_Contains(out, e.src.key.pub) || pkgman.Strings_Contains(out, "BEGIN") {
		t.Error("a key was printed")
	}
}

func TestStatusTextEdges(t *testing.T) {
	e := newEnv(t)
	h := e.history(t)
	e.install(t)
	e.repo.Checkout(h.side, false)
	if out, _ := e.m.StatusText(ctx()); !pkgman.Strings_Contains(out, "Position:       detached (after db-rollback or db-switch), not on the mainline history") {
		t.Errorf("side: %q", out)
	}
	e.repo.Checkout(h.tip, false)
	if out, _ := e.m.StatusText(ctx()); !pkgman.Strings_Contains(out, "db-switch), at a commit after the newest release\n") {
		t.Errorf("newest commit: %q", out)
	}

	// No release yet.
	e4 := newEnv(t)
	c := e4.src.commit(t, sign(t, dbFiles("0.1.0", "0.1.0", 1), "0.1.0", e4.src.key), "")
	e4.repo.Ensure(ctx())
	e4.m.Switch(ctx(), c)
	if out, err := e4.m.StatusText(ctx()); err != nil || !pkgman.Strings_Contains(out, "Newest release: none\n") {
		t.Errorf("no release: %q %v", out, err)
	}

	e2 := newEnv(t)
	e2.src.release(t, "0.1.0")
	e2.repo.Ensure(ctx())
	_, err := e2.m.StatusText(ctx())
	wantID(t, err, "gitman.no_db")

	// No DB folder, online or not.
	e3 := newEnv(t)
	e3.src.release(t, "0.1.0")
	_, err = e3.m.StatusText(ctx())
	wantID(t, err, "gitman.no_db")
	e3.src.offline(t)
	_, err = e3.m.StatusText(ctx())
	wantID(t, err, "gitman.no_db")
}
