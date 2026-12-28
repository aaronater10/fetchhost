package gitman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// state is what a refused move must not change: the managed files, HEAD
// and the integrity record.
func (e *env) state(t *testing.T) string {
	t.Helper()
	s := ""
	for _, name := range append(append([]string{}, managed...), models.DBManifestFile) {
		data, _ := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(e.dbDir, name))
		s += name + "=" + string(data) + "\n"
	}
	st, err := e.repo.Status()
	s += pkgman.Fmt_Sprintf("%s %v %v\n", st.Head.Hash, st.OnMainline, err)
	return s + snapshot(t, e.m.StateDir)
}

// recordMatches checks the integrity record is the manifest at HEAD.
func (e *env) recordMatches(t *testing.T) {
	t.Helper()
	if err := tools.CheckDBRecord(e.m.StateDir, e.dbDir, managed, e.m.Keys); err != nil {
		t.Errorf("record: %v", err)
	}
	mf, _, _ := e.repo.ManifestAt(e.head(t).Hash)
	if saved, _, _ := tools.ReadDBRecord(e.m.StateDir); string(saved) != string(mf) {
		t.Error("the record is not HEAD's manifest")
	}
}

func TestInstall(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	two := e.src.release(t, "0.2.0")
	if err := e.m.Install(ctx()); err != nil {
		t.Fatal(err)
	}
	if out := e.out.String(); out != "No database yet, so it is downloaded first.\nDownloaded the database: v0.2.0 ("+two[:7]+").\n\n" {
		t.Errorf("screen %q", out)
	}
	st, _ := e.repo.Status()
	if st.Head.Hash != two || !st.OnMainline || st.Fresh || e.file(t, "alias.fhdb") != dbFiles("0.2.0", "0.1.0", 1)["alias.fhdb"] {
		t.Errorf("status %+v", st)
	}
	e.recordMatches(t)
	if p := perm(t, e.m.StateDir); p != 0o700 {
		t.Errorf("state folder mode %o", p)
	}
	if len(leftovers(e.dbDir)) != 0 || len(e.ask.asked) != 0 {
		t.Error("leftovers or questions")
	}

	// A DB that is there already is left alone.
	before := e.state(t)
	if err := e.m.Install(ctx()); err != nil || e.state(t) != before {
		t.Errorf("second Install: %v", err)
	}
}

func perm(t *testing.T, path string) pkgman.IO_fs_FileMode {
	t.Helper()
	info, err := pkgman.OS_Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestInstallRefused(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	e.src.commit(t, dbFiles("0.2.0", "0.1.0", 1), "v0.2.0") // not signed
	err := e.m.Install(ctx())
	wantID(t, err, "gitman.unsigned")
	// The new clone is removed, so the next run starts again.
	if exists(e.dbDir) || exists(e.m.StateDir) || len(leftovers(e.dbDir)) != 0 {
		t.Error("something was left")
	}
	e.reopen()
	e.src.release(t, "0.2.1")
	if err := e.m.Install(ctx()); err != nil || e.head(t).Tags[0] != "v0.2.1" {
		t.Errorf("next run: %v", err)
	}
}

func TestUpdate(t *testing.T) {
	e := newEnv(t)
	one := e.src.release(t, "0.1.0")
	e.install(t)

	before := e.state(t)
	out, err := e.m.Update(ctx())
	if err != nil || out != "The database is up to date: v0.1.0 ("+one[:7]+")." || e.state(t) != before {
		t.Fatalf("newest: %q %v", out, err)
	}

	two := e.src.release(t, "0.2.0")
	out, err = e.m.Update(ctx())
	if err != nil || out != "Moved the database from v0.1.0 ("+one[:7]+") to v0.2.0 ("+two[:7]+")." {
		t.Fatalf("newer: %q %v", out, err)
	}
	if st, _ := e.repo.Status(); st.Head.Hash != two || !st.OnMainline {
		t.Errorf("status %+v", st)
	}
	e.recordMatches(t)

	// From a detached older commit, Update goes back to the newest release.
	e.repo.Checkout(one, false)
	if out, err := e.m.Update(ctx()); err != nil || !pkgman.Strings_HasPrefix(out, "Moved the database from v0.1.0") {
		t.Errorf("detached: %q %v", out, err)
	}
	if st, _ := e.repo.Status(); !st.OnMainline {
		t.Error("not back on the mainline")
	}

	// Offline: the current DB stays.
	e.src.offline(t)
	before = e.state(t)
	_, err = e.m.Update(ctx())
	wantID(t, err, "gitman.fetch_failed")
	if e.state(t) != before {
		t.Error("an offline update changed the DB")
	}
	if len(e.ask.asked) != 0 {
		t.Errorf("asked %v", e.ask.asked)
	}
}

// The history of the real DB repo: each release is a merge and then the commit
// that signs it. Users only ever see the releases.
func TestMergesBetweenReleases(t *testing.T) {
	e := newEnv(t)
	e.src.merge(t, "0.1.0")
	_, err := e.m.Update(ctx())
	wantID(t, err, "gitman.no_release")
	if exists(e.dbDir) {
		t.Error("a clone without a release was kept")
	}
	e.reopen()
	one := e.src.release(t, "0.1.0")

	// A merge waits for signing: a first run and an update get v0.1.0.
	merge := e.src.merge(t, "0.2.0")
	e.install(t)
	if h := e.head(t); h.Hash != one {
		t.Fatalf("first run: %+v", h)
	}
	e.recordMatches(t)
	if out, err := e.m.Update(ctx()); err != nil || out != "The database is up to date: v0.1.0 ("+one[:7]+")." {
		t.Errorf("waiting: %q %v", out, err)
	}
	if rev, err := e.m.Check(ctx(), MoveUpdate, ""); err != nil || rev.Hash != one {
		t.Errorf("check while waiting: %+v %v", rev, err)
	}

	// Signed: update gets it, and rollback skips the merge.
	two := e.src.release(t, "0.2.0")
	if out, err := e.m.Update(ctx()); err != nil || !pkgman.Strings_HasSuffix(out, " to v0.2.0 ("+two[:7]+").") {
		t.Errorf("signed: %q %v", out, err)
	}
	if rev, err := e.m.Check(ctx(), MoveRollback, ""); err != nil || rev.Hash != one {
		t.Errorf("check rollback: %+v %v", rev, err)
	}
	if out, err := e.m.Rollback(ctx()); err != nil || out != "Moved the database from v0.2.0 ("+two[:7]+") to v0.1.0 ("+one[:7]+")." {
		t.Errorf("rollback: %q %v", out, err)
	}
	e.recordMatches(t)

	// The merge can still be named, and is refused.
	before := e.state(t)
	_, err = e.m.Switch(ctx(), merge)
	wantID(t, err, "gitman.hash_mismatch")
	if e.state(t) != before {
		t.Error("a refused switch changed the DB")
	}
}

func TestUpdateWithoutDB(t *testing.T) {
	e := newEnv(t)
	two := e.src.release(t, "0.2.0")
	if out, err := e.m.Update(ctx()); err != nil || out != "Downloaded the database: v0.2.0 ("+two[:7]+")." {
		t.Fatalf("%q %v", out, err)
	}
	e2 := newEnv(t)
	e2.src.commit(t, dbFiles("0.2.0", "0.1.0", 1), "v0.2.0")
	_, err := e2.m.Update(ctx())
	wantID(t, err, "gitman.unsigned")
	if exists(e2.dbDir) {
		t.Error("a clone that could not be used was kept")
	}
}

func TestUpdateRefusesBadTip(t *testing.T) {
	other := newKey(t)
	cases := []struct {
		name  string
		files func(t *testing.T, key testKey) map[string]string
		setup func(m *Manager)
		id    string
	}{
		{"unsigned", func(t *testing.T, key testKey) map[string]string { return dbFiles("0.2.0", "0.1.0", 1) }, nil, "gitman.unsigned"},
		{"no signature file", func(t *testing.T, key testKey) map[string]string {
			f := sign(t, dbFiles("0.2.0", "0.1.0", 1), "0.2.0", key)
			delete(f, models.DBManifestSigFile)
			return f
		}, nil, "gitman.unsigned"},
		{"other key", func(t *testing.T, key testKey) map[string]string {
			return sign(t, dbFiles("0.2.0", "0.1.0", 1), "0.2.0", other)
		}, nil, "gitman.signature_bad"},
		{"tampered file", func(t *testing.T, key testKey) map[string]string {
			f := sign(t, dbFiles("0.2.0", "0.1.0", 1), "0.2.0", key)
			f["alias.fhdb"] += " "
			return f
		}, nil, "gitman.hash_mismatch"},
		{"tampered manifest", func(t *testing.T, key testKey) map[string]string {
			f := sign(t, dbFiles("0.2.0", "0.1.0", 1), "0.2.0", key)
			f[models.DBManifestFile] = pkgman.Strings_Replace(f[models.DBManifestFile], "0.2.0", "0.2.9", 1)
			return f
		}, nil, "gitman.signature_bad"},
		{"manifest lists too few files", func(t *testing.T, key testKey) map[string]string {
			files := dbFiles("0.2.0", "0.1.0", 1)
			f := sign(t, map[string]string{"fetchhost.fhdb": files["fetchhost.fhdb"]}, "0.2.0", key)
			f["alias.fhdb"] = files["alias.fhdb"]
			return f
		}, nil, "gitman.hash_mismatch"},
		{"managed file missing", func(t *testing.T, key testKey) map[string]string {
			f := sign(t, dbFiles("0.2.0", "0.1.0", 1), "0.2.0", key)
			delete(f, "alias.fhdb")
			return f
		}, nil, "gitman.files_missing"},
		{"bad header", func(t *testing.T, key testKey) map[string]string {
			f := dbFiles("0.2.0", "0.1.0", 1)
			f["alias.fhdb"] = "{\"db_schema\": 1}\n"
			return sign(t, f, "0.2.0", key)
		}, nil, "gitman.invalid"},
		{"not a valid DB", func(t *testing.T, key testKey) map[string]string {
			return sign(t, dbFiles("0.2.0", "0.1.0", 1), "0.2.0", key)
		}, func(m *Manager) {
			m.Validate = func(map[string][]byte) *models.AppError {
				return models.NewAppError("dbman.invalid_field", nil).With("file", "alias.fhdb").With("field", "entries")
			}
		}, "gitman.invalid"},
		{"needs a newer fetchhost", func(t *testing.T, key testKey) map[string]string {
			return sign(t, dbFiles("0.2.0", "0.3.0", 1), "0.2.0", key)
		}, nil, "gitman.needs_newer"},
		{"newer schema", func(t *testing.T, key testKey) map[string]string {
			return sign(t, dbFiles("0.2.0", "0.1.0", 2), "0.2.0", key)
		}, nil, "gitman.needs_newer"},
		{"too old for this fetchhost", func(t *testing.T, key testKey) map[string]string {
			return sign(t, dbFiles("0.2.0", "0.1.0", 1), "0.2.0", key)
		}, func(m *Manager) { m.Schema = models.SchemaRange{Min: 2, Max: 3} }, "gitman.needs_older"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			one := e.src.release(t, "0.0.9")
			e.src.release(t, "0.1.0")
			e.install(t)
			bad := e.src.commit(t, c.files(t, e.src.key), "v0.2.0")
			if c.setup != nil {
				c.setup(e.m)
			}
			before := e.state(t)
			_, err := e.m.Update(ctx())
			wantID(t, err, c.id)
			if err.Args["rev"] != "v0.2.0 ("+bad[:7]+")" {
				t.Errorf("rev %q", err.Args["rev"])
			}
			text := errman.Text(err)
			if !pkgman.Strings_Contains(text, "The current database was kept") {
				t.Errorf("message %q", text)
			}
			// No step back to an older tag, and no question.
			if e.state(t) != before || e.head(t).Hash == one || len(e.ask.asked) != 0 {
				t.Error("the current DB changed")
			}
		})
	}
}

func TestEditedFiles(t *testing.T) {
	e := newEnv(t)
	one := e.src.release(t, "0.1.0")
	two := e.src.release(t, "0.2.0")
	e.install(t)
	edit := func() {
		pkgman.OS_WriteFile(pkgman.Path_filepath_Join(e.dbDir, "alias.fhdb"), []byte("my change"), 0o644)
	}
	warning := "These managed database files were changed on this machine: \"alias.fhdb\".\n" +
		"Moving the database overwrites them, and the changes will be lost.\n"

	// Update warns, restores and never asks.
	edit()
	out, err := e.m.Update(ctx())
	if err != nil || out != "Restored the database at v0.2.0 ("+two[:7]+")." || e.out.String() != warning || len(e.ask.asked) != 0 {
		t.Fatalf("update: %q %v %q", out, err, e.out.String())
	}
	if e.file(t, "alias.fhdb") != dbFiles("0.2.0", "0.1.0", 1)["alias.fhdb"] {
		t.Error("not restored")
	}

	// Rollback and Switch name the files and ask.
	for _, move := range []struct {
		name string
		run  func() (string, *models.AppError)
	}{
		{"rollback", func() (string, *models.AppError) { return e.m.Rollback(ctx()) }},
		{"switch", func() (string, *models.AppError) { return e.m.Switch(ctx(), "v0.1.0") }},
	} {
		edit()
		e.answer("n")
		before := e.state(t)
		out, err := move.run()
		if err != nil || out != KeptText || e.state(t) != before || e.out.String() != warning ||
			pkgman.Strings_Join(e.ask.asked, "|") != "Continue? (y/n)" {
			t.Fatalf("%s n: %q %v %v", move.name, out, err, e.ask.asked)
		}
		e.answer()
		before = e.state(t)
		if _, err := move.run(); err == nil || err.ID != "errman.internal" || e.state(t) != before {
			t.Errorf("%s stopped: %v", move.name, err)
		}
		e.answer("y")
		out, err = move.run()
		if err != nil || out != "Moved the database from v0.2.0 ("+two[:7]+") to v0.1.0 ("+one[:7]+")." {
			t.Fatalf("%s y: %q %v", move.name, out, err)
		}
		if e.file(t, "alias.fhdb") != dbFiles("0.1.0", "0.1.0", 1)["alias.fhdb"] {
			t.Errorf("%s: edits not replaced", move.name)
		}
		e.recordMatches(t)
		e.answer()
		if _, err := e.m.Update(ctx()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCustomProblems(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	e.src.release(t, "0.2.0")
	e.install(t)
	var seen map[string][]byte
	e.m.CustomProblems = func(files map[string][]byte) []string {
		seen = files
		return []string{`custom command "df -x" uses an alias that is gone`}
	}
	e.src.release(t, "0.3.0")
	out, err := e.m.Update(ctx())
	if err != nil || !pkgman.Strings_HasPrefix(out, "Moved the database") || len(e.ask.asked) != 0 {
		t.Fatalf("update: %q %v", out, err)
	}
	screen := e.out.String()
	if !pkgman.Strings_Contains(screen, "Your custom database files do not fit v0.3.0") ||
		!pkgman.Strings_Contains(screen, `  - custom command "df -x" uses an alias that is gone`) ||
		!pkgman.Strings_Contains(screen, "entries that do not fit are skipped") {
		t.Errorf("screen %q", screen)
	}
	if string(seen["alias.fhdb"]) != dbFiles("0.3.0", "0.1.0", 1)["alias.fhdb"] {
		t.Error("the check did not get the new files")
	}

	e.answer("n")
	before := e.state(t)
	if out, err := e.m.Rollback(ctx()); err != nil || out != KeptText || e.state(t) != before || len(e.ask.asked) != 1 {
		t.Errorf("rollback n: %q %v", out, err)
	}
	e.answer("y")
	if out, err := e.m.Switch(ctx(), "v0.1.0"); err != nil || !pkgman.Strings_HasPrefix(out, "Moved") {
		t.Errorf("switch y: %q %v", out, err)
	}
	// No problems: no question.
	e.m.CustomProblems = func(map[string][]byte) []string { return nil }
	e.answer()
	if _, err := e.m.Rollback(ctx()); err != nil && err.ID != "gitman.no_earlier" {
		t.Errorf("no problems: %v", err)
	}
}

func TestRollback(t *testing.T) {
	e := newEnv(t)
	one := e.src.release(t, "0.1.0")
	two := e.src.release(t, "0.2.0")
	e.install(t)
	e.src.release(t, "0.3.0")
	e.src.offline(t) // Rollback works without the network

	out, err := e.m.Rollback(ctx())
	if err != nil || out != "Moved the database from v0.2.0 ("+two[:7]+") to v0.1.0 ("+one[:7]+")." {
		t.Fatalf("%q %v", out, err)
	}
	if st, _ := e.repo.Status(); st.OnMainline || st.Head.Hash != one || st.Behind != 1 {
		t.Errorf("status %+v", st)
	}
	e.recordMatches(t)
	_, err = e.m.Rollback(ctx())
	wantID(t, err, "gitman.no_earlier")

	// A rollback to a release that is not usable is refused.
	e2 := newEnv(t)
	e2.src.commit(t, dbFiles("0.1.0", "0.1.0", 1), "v0.1.0")
	e2.src.release(t, "0.2.0")
	e2.install(t)
	before := e2.state(t)
	_, err = e2.m.Rollback(ctx())
	wantID(t, err, "gitman.unsigned")
	if e2.state(t) != before {
		t.Error("a refused rollback changed the DB")
	}

	// Not checked out yet.
	e3 := newEnv(t)
	e3.src.release(t, "0.1.0")
	e3.repo.Ensure(ctx())
	_, err = e3.m.Rollback(ctx())
	wantID(t, err, "gitman.no_db")
}

func TestSwitch(t *testing.T) {
	e := newEnv(t)
	one := e.src.release(t, "0.1.0")
	two := e.src.release(t, "0.2.0")
	e.install(t)

	for _, spec := range []string{"v0.1.0", one, one[:4], " " + one[:10] + " "} {
		e.repo.Checkout(two, true)
		out, err := e.m.Switch(ctx(), spec)
		if err != nil || out != "Moved the database from v0.2.0 ("+two[:7]+") to v0.1.0 ("+one[:7]+")." {
			t.Fatalf("%q: %q %v", spec, out, err)
		}
		if st, _ := e.repo.Status(); st.OnMainline || st.Head.Hash != one {
			t.Errorf("%q: %+v", spec, st)
		}
		e.recordMatches(t)
	}
	if out, err := e.m.Switch(ctx(), "v0.1.0"); err != nil || out != "The database is already at v0.1.0 ("+one[:7]+")." {
		t.Errorf("already: %q %v", out, err)
	}
	for _, spec := range []string{one[:3], "v9.9.9", "main", "HEAD~1"} {
		_, err := e.m.Switch(ctx(), spec)
		wantID(t, err, "gitman.rev_not_found")
	}

	// It fetches first, so a new tag can be used at once.
	three := e.src.release(t, "0.3.0")
	if out, err := e.m.Switch(ctx(), "v0.3.0"); err != nil || !pkgman.Strings_HasSuffix(out, "to v0.3.0 ("+three[:7]+").") {
		t.Errorf("new tag: %q %v", out, err)
	}

	// Offline it uses the local copy and says so.
	e.src.offline(t)
	e.answer()
	out, err := e.m.Switch(ctx(), "v0.2.0")
	if err != nil || !pkgman.Strings_HasPrefix(out, "Moved") ||
		!pkgman.Strings_HasPrefix(e.out.String(), "Could not check for new database versions (") ||
		!pkgman.Strings_Contains(e.out.String(), "), so the local copy is used.") {
		t.Errorf("offline: %q %v %q", out, err, e.out.String())
	}
	_, err = e.m.Switch(ctx(), "v9.9.9")
	wantID(t, err, "gitman.fetch_failed")
}

func TestIntegrityRecord(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	two := e.src.release(t, "0.2.0")
	e.install(t)
	if !e.m.recordOK() {
		t.Fatal("record not ok after install")
	}

	// A record that does not match the files is found, and Update puts the
	// DB and the record right.
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(e.m.StateDir, models.DBManifestFile), []byte("{}"), 0o600)
	if e.m.recordOK() {
		t.Error("a bad record passed")
	}
	if out, err := e.m.Update(ctx()); err != nil || out != "Restored the database at v0.2.0 ("+two[:7]+")." {
		t.Fatalf("%q %v", out, err)
	}
	e.recordMatches(t)
	pkgman.OS_Remove(pkgman.Path_filepath_Join(e.m.StateDir, models.DBManifestSigFile))
	if e.m.recordOK() {
		t.Error("a record without its signature passed")
	}
	e.m.Update(ctx())

	// A development run does not need the record.
	pkgman.OS_RemoveAll(e.m.StateDir)
	e.m.CheckRecord = false
	if !e.m.recordOK() {
		t.Error("development run needs the record")
	}
	if out, _ := e.m.Update(ctx()); !pkgman.Strings_HasPrefix(out, "The database is up to date") {
		t.Errorf("dev run: %q", out)
	}
	e.m.CheckRecord = true
	e.m.Update(ctx())

	// When the record cannot be written, the DB and the old record go back.
	oldRecord, _, _ := tools.ReadDBRecord(e.m.StateDir)
	sigPath := pkgman.Path_filepath_Join(e.m.StateDir, models.DBManifestSigFile)
	pkgman.OS_Remove(sigPath)
	pkgman.OS_MkdirAll(pkgman.Path_filepath_Join(sigPath, "block"), 0o700)
	_, err := e.m.Switch(ctx(), "v0.1.0")
	wantID(t, err, "gitman.record_failed")
	if err.Args["rollback"] != "The database was moved back to v0.2.0 ("+two[:7]+")." {
		t.Errorf("rollback %q", err.Args["rollback"])
	}
	if st, _ := e.repo.Status(); st.Head.Hash != two || !st.OnMainline || len(st.Edited) != 0 {
		t.Errorf("not moved back: %+v", st)
	}
	if now, _ := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(e.m.StateDir, models.DBManifestFile)); string(now) != string(oldRecord) {
		t.Error("the old record did not come back")
	}
}

func TestReadable(t *testing.T) {
	e := newEnv(t)
	good := e.src.release(t, "0.1.0")
	newer := e.src.commit(t, sign(t, dbFiles("0.2.0", "0.4.0", 1), "0.2.0", e.src.key), "")
	f := dbFiles("0.3.0", "0.1.0", 1)
	f["alias.fhdb"] = "not json"
	broken := e.src.commit(t, f, "")
	e.repo.Ensure(ctx())
	if r := e.m.Readable(good); r != "" {
		t.Errorf("good: %q", r)
	}
	if r := e.m.Readable(newer); r != "needs fetchhost >= 0.4.0" {
		t.Errorf("newer: %q", r)
	}
	if r := e.m.Readable(broken); r != "has a bad header" {
		t.Errorf("broken: %q", r)
	}
	e.m.Schema = models.SchemaRange{Min: 2, Max: 2}
	if r := e.m.Readable(good); r != "too old for this fetchhost" {
		t.Errorf("older: %q", r)
	}
	// A development build reads any version of a known schema.
	e.m.Schema = models.SchemaRange{Min: 1, Max: 1}
	e.m.AppVersion = models.DevAppVersion
	if r := e.m.Readable(newer); r != "" {
		t.Errorf("dev build: %q", r)
	}
}

func TestSmallHelpers(t *testing.T) {
	if Label(models.DBRev{Short: "abc1234"}) != "abc1234" ||
		Label(models.DBRev{Short: "abc1234", Tags: []string{"v0.2.1", "v0.2.0"}}) != "v0.2.1, v0.2.0 (abc1234)" {
		t.Error("Label")
	}
	if quoteAll([]string{"a.fhdb", "b c"}) != `"a.fhdb", "b c"` || quoteAll(nil) != "" {
		t.Error("quoteAll")
	}
	m := &Manager{}
	if ok, err := m.confirm(ctx(), false); !ok || err != nil {
		t.Error("confirm without asking")
	}
	m.say("nothing to write to")
	if s, err := m.kept(nil); s != KeptText || err != nil {
		t.Error("kept")
	}
	if _, err := m.kept(models.NewAppError("gitman.no_db", nil)); err == nil || err.ID != "gitman.no_db" {
		t.Error("kept passes app errors")
	}
	if plural(1, "newer commit") != "1 newer commit" || plural(3, "newer commit") != "3 newer commits" {
		t.Error("plural")
	}
}
