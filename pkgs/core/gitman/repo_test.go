package gitman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestEnsure(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	cloned, err := e.repo.Ensure(ctx())
	if err != nil || !cloned {
		t.Fatalf("first clone: %v %v", cloned, err)
	}
	if !exists(pkgman.Path_filepath_Join(e.dbDir, ".git")) || len(leftovers(e.dbDir)) != 0 {
		t.Errorf("leftovers %v", leftovers(e.dbDir))
	}
	// Nothing is checked out until the tip is verified.
	if exists(pkgman.Path_filepath_Join(e.dbDir, "fetchhost.fhdb")) {
		t.Error("files checked out by the clone")
	}
	if st, err := e.repo.Status(); err != nil || !st.Fresh {
		t.Errorf("status %+v %v", st, err)
	}
	before := snapshot(t, e.dbDir)
	if cloned, err := e.repo.Ensure(ctx()); err != nil || cloned || snapshot(t, e.dbDir) != before {
		t.Errorf("second Ensure: %v %v", cloned, err)
	}
}

func TestEnsureFails(t *testing.T) {
	e := newEnv(t)
	// The source has no commits yet.
	_, err := e.repo.Ensure(ctx())
	wantID(t, err, "gitman.download_failed")
	if exists(e.dbDir) || len(leftovers(e.dbDir)) != 0 {
		t.Errorf("empty: %v, left %v", err.Args, leftovers(e.dbDir))
	}

	// Not reachable at all.
	e.src.release(t, "0.1.0")
	e.src.offline(t)
	_, err = e.repo.Ensure(ctx())
	wantID(t, err, "gitman.download_failed")
	if err.Args["url"] != e.src.url || exists(e.dbDir) || len(leftovers(e.dbDir)) != 0 {
		t.Errorf("offline: %v, left %v", err.Args, leftovers(e.dbDir))
	}

	// An existing DB is never replaced by a clone.
	writeDB := pkgman.Path_filepath_Join(e.dbDir, "fetchhost.fhdb")
	pkgman.OS_MkdirAll(e.dbDir, 0o755)
	pkgman.OS_WriteFile(writeDB, []byte("mine"), 0o644)
	if cloned, err := e.repo.Ensure(ctx()); err != nil || cloned {
		t.Errorf("existing: %v %v", cloned, err)
	}
	if data, _ := pkgman.OS_ReadFile(writeDB); string(data) != "mine" {
		t.Error("the existing DB changed")
	}

	// A stopped clone.
	e2 := newEnv(t)
	e2.src.release(t, "0.1.0")
	stopped, cancel := pkgman.Context_WithCancel(ctx())
	cancel()
	_, err = e2.repo.Ensure(stopped)
	wantID(t, err, "gitman.download_failed")
	if err.Args["reason"] != "stopped" || exists(e2.dbDir) || len(leftovers(e2.dbDir)) != 0 {
		t.Errorf("stopped: %v, left %v", err.Args, leftovers(e2.dbDir))
	}
}

func exists(path string) bool {
	_, err := pkgman.OS_Lstat(path)
	return err == nil
}

func TestOpenChecks(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	_, err := e.repo.Head()
	wantID(t, err, "gitman.no_db")
	e.repo.Ensure(ctx())

	// A clone from somewhere else is not used.
	other := NewRepo(e.dbDir, "file:///somewhere/else", "main", managed)
	for _, f := range []func() *models.AppError{
		func() *models.AppError { _, err := other.Head(); return err },
		func() *models.AppError { return other.Fetch(ctx()) },
		func() *models.AppError { return other.Checkout(e.head(t).Hash, true) },
	} {
		err := f()
		wantID(t, err, "gitman.wrong_origin")
		if err.Args["dir"] != e.dbDir || err.Args["url"] != "file:///somewhere/else" {
			t.Errorf("args %v", err.Args)
		}
	}
	// No origin at all.
	r, _ := pkgman.Git_PlainOpen(e.dbDir)
	r.DeleteRemote("origin")
	_, err = NewRepo(e.dbDir, e.src.url, "main", managed).Head()
	wantID(t, err, "gitman.wrong_origin")

	// A folder that is not a clone.
	plain := pkgman.Path_filepath_Join(t.TempDir(), "db")
	pkgman.OS_MkdirAll(plain, 0o755)
	_, err = NewRepo(plain, e.src.url, "main", managed).Tags()
	wantID(t, err, "gitman.not_clone")
}

func TestTagsAndRevisions(t *testing.T) {
	e := newEnv(t)
	h := e.history(t)
	e.src.tag(t, "v0.2.1", h.c2, true) // a second release tag on one commit
	e.repo.Ensure(ctx())

	tags, err := e.repo.Tags()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	if got := pkgman.Strings_Join(names, " "); got != "v0.9.0 v0.3.0 v0.2.1 v0.2.0 v0.1.0" {
		t.Errorf("tags %s", got)
	}
	if tags[3].Hash != h.c2 || tags[1].Hash != h.c3 {
		t.Error("tags point at the wrong commits")
	}
	if at, _ := e.repo.TagsAt(h.c2); pkgman.Strings_Join(at, " ") != "v0.2.1 v0.2.0" {
		t.Errorf("TagsAt %v", at)
	}
	if at, _ := e.repo.TagsAt(h.tip); len(at) != 0 {
		t.Errorf("tip tags %v", at)
	}

	// Not the untagged newest commit, and not v0.9.0, which is not on main.
	newest, err := e.repo.NewestRelease()
	if err != nil || newest.Hash != h.c3 || newest.Short != h.c3[:7] || pkgman.Strings_Join(newest.Tags, " ") != "v0.3.0" {
		t.Errorf("newest %+v %v", newest, err)
	}
	for from, want := range map[string]string{h.tip: h.c3, h.c3: h.c2, h.c2: h.c1, h.side: h.c3} {
		if rev, err := e.repo.ReleaseBefore(from); err != nil || rev.Hash != want {
			t.Errorf("ReleaseBefore(%s) = %s %v", from[:7], rev.Hash, err)
		}
	}
	_, err = e.repo.ReleaseBefore(h.c1)
	wantID(t, err, "gitman.no_earlier")
	if err.Args["rev"] != "v0.1.0 ("+h.c1[:7]+")" {
		t.Errorf("args %v", err.Args)
	}
	_, err = e.repo.ReleaseBefore(pkgman.Strings_Repeat("ab", 20))
	wantID(t, err, "gitman.repo_error")

	for spec, want := range map[string]string{
		"v0.2.0": h.c2, "v0.3.0": h.c3, "v0.9.0": h.side, h.c1: h.c1, h.c2[:4]: h.c2, h.c3[:12]: h.c3,
		pkgman.Strings_ToUpper(h.tip[:8]): h.tip,
	} {
		rev, err := e.repo.ResolveRevision(spec)
		if err != nil || rev.Hash != want {
			t.Errorf("ResolveRevision(%q) = %s %v", spec, rev.Hash, err)
		}
	}
	if rev, _ := e.repo.ResolveRevision("v0.2.1"); pkgman.Strings_Join(rev.Tags, " ") != "v0.2.1 v0.2.0" {
		t.Errorf("tags of a resolved revision %v", rev.Tags)
	}
	for _, spec := range []string{h.c1[:3], "v9.9.9", "main", "origin/main", "HEAD", "HEAD~1", "v0.3.0^", "zzzz", "",
		pkgman.Strings_Repeat("ab", 20), h.c1 + "0"} {
		_, err := e.repo.ResolveRevision(spec)
		wantID(t, err, "gitman.rev_not_found")
	}
	// A tag name that is not a release tag still names its commit.
	if rev, err := e.repo.ResolveRevision("latest"); err != nil || rev.Hash != h.c2 {
		t.Errorf("latest: %v", err)
	}
}

func TestIsReleaseTag(t *testing.T) {
	for _, name := range []string{"v0.1.0", "v1.2.3", "v10.20.30"} {
		if !IsReleaseTag(name) {
			t.Errorf("%q refused", name)
		}
	}
	for _, name := range []string{"", "v1", "v1.2", "1.2.3", "v1.2.3-rc.1", "v1.2.3+b", "v01.2.3", "V1.2.3", "latest", "v1.2.3 "} {
		if IsReleaseTag(name) {
			t.Errorf("%q allowed", name)
		}
	}
}

// ambiguousPrefix finds a 4-character prefix shared by two commits.
func TestAmbiguousPrefix(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	seen := map[string]string{}
	prefix := ""
	for i := 0; i < 2000 && prefix == ""; i++ {
		h := e.src.commit(t, sign(t, dbFiles("0.1.0", "0.1.0", 1), "0.1.0", e.src.key), "")
		if _, ok := seen[h[:4]]; ok {
			prefix = h[:4]
		}
		seen[h[:4]] = h
	}
	if prefix == "" {
		t.Skip("no shared prefix found")
	}
	e.repo.Ensure(ctx())
	_, err := e.repo.ResolveRevision(prefix)
	wantID(t, err, "gitman.rev_ambiguous")
	if rev, err := e.repo.ResolveRevision(seen[prefix][:12]); err != nil || rev.Hash != seen[prefix] {
		t.Errorf("a longer prefix: %v", err)
	}
}

func TestReadFromGit(t *testing.T) {
	e := newEnv(t)
	h := e.history(t)
	unsigned := e.src.commit(t, dbFiles("0.4.0", "0.1.0", 1), "")
	bad := dbFiles("0.5.0", "0.1.0", 1)
	bad["alias.fhdb"] = "{\"db_schema\": 1}\n"
	broken := e.src.commit(t, bad, "")
	e.repo.Ensure(ctx())
	if err := e.repo.Checkout(h.c1, true); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, e.dbDir)

	files, err := e.repo.FilesAt(h.c3, []string{"fetchhost.fhdb", "extra.txt", "missing.fhdb"})
	if err != nil || len(files) != 2 || string(files["extra.txt"]) != "only in 0.3.0\n" ||
		string(files["fetchhost.fhdb"]) != dbFiles("0.3.0", "0.1.0", 1)["fetchhost.fhdb"] {
		t.Errorf("FilesAt: %v %v", len(files), err)
	}
	_, err = e.repo.FilesAt(pkgman.Strings_Repeat("ab", 20), managed)
	wantID(t, err, "gitman.repo_error")

	hd, err := e.repo.HeaderAt(h.c2, "alias.fhdb")
	if err != nil || hd.Schema != 1 || hd.MinAppVersion != "0.1.0" || hd.ContentVersion != "0.2.0" {
		t.Errorf("HeaderAt: %+v %v", hd, err)
	}
	_, err = e.repo.HeaderAt(h.c2, "missing.fhdb")
	wantID(t, err, "gitman.files_missing")
	if _, err := e.repo.HeaderAt(broken, "alias.fhdb"); err == nil || err.Args["file"] != "alias.fhdb" || err.Args["field"] != "header" {
		t.Errorf("bad header: %v", err)
	}

	mf, sig, err := e.repo.ManifestAt(h.c3)
	if err != nil || !pkgman.Strings_Contains(string(mf), `"db_version": "0.3.0"`) || len(sig) == 0 {
		t.Errorf("ManifestAt: %v", err)
	}
	_, _, err = e.repo.ManifestAt(unsigned)
	wantID(t, err, "gitman.unsigned")
	if err.Args["rev"] != unsigned[:7] {
		t.Errorf("args %v", err.Args)
	}

	if snapshot(t, e.dbDir) != before {
		t.Error("reading from git changed the working folder")
	}
}

func TestCheckoutAndStatus(t *testing.T) {
	e := newEnv(t)
	h := e.history(t)
	e.repo.Ensure(ctx())

	// The mainline tip, on the branch.
	if err := e.repo.Checkout(h.tip, true); err != nil {
		t.Fatal(err)
	}
	st, err := e.repo.Status()
	if err != nil || st.Fresh || !st.OnMainline || st.Head.Hash != h.tip || st.Newest.Hash != h.c3 || st.Behind != 0 || len(st.Edited) != 0 {
		t.Fatalf("tip: %+v %v", st, err)
	}
	if exists(pkgman.Path_filepath_Join(e.dbDir, "extra.txt")) {
		t.Error("extra.txt is not in the tip")
	}
	if err := e.repo.Checkout(h.c3, false); err != nil || e.file(t, "extra.txt") != "only in 0.3.0\n" {
		t.Fatalf("v0.3.0: %v", err)
	}

	// An older tag, detached: a tracked file the commit lacks goes.
	rev, _ := e.repo.ResolveRevision("v0.2.0")
	if err := e.repo.Checkout(rev.Hash, false); err != nil {
		t.Fatal(err)
	}
	st, _ = e.repo.Status()
	if st.OnMainline || st.Head.Hash != h.c2 || st.Behind != 1 || pkgman.Strings_Join(st.Head.Tags, " ") != "v0.2.0" {
		t.Errorf("v0.2.0: %+v", st)
	}
	if exists(pkgman.Path_filepath_Join(e.dbDir, "extra.txt")) {
		t.Error("working folder not as at v0.2.0")
	}
	if e.file(t, "fetchhost.fhdb") != dbFiles("0.2.0", "0.1.0", 1)["fetchhost.fhdb"] {
		t.Error("files not from v0.2.0")
	}

	// Edited and removed managed files are listed; others are not.
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(e.dbDir, "fetchhost.fhdb"), []byte("changed"), 0o644)
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(e.dbDir, models.DBManifestFile), []byte("changed"), 0o644)
	if st, _ := e.repo.Status(); pkgman.Strings_Join(st.Edited, ",") != "fetchhost.fhdb" {
		t.Errorf("edited %v", st.Edited)
	}
	pkgman.OS_Remove(pkgman.Path_filepath_Join(e.dbDir, "alias.fhdb"))
	if st, _ := e.repo.Status(); pkgman.Strings_Join(st.Edited, ",") != "fetchhost.fhdb,alias.fhdb" {
		t.Errorf("removed %v", st.Edited)
	}

	// A hash checkout puts the edits back.
	if err := e.repo.Checkout(h.c1, false); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.repo.Status(); st.Head.Hash != h.c1 || len(st.Edited) != 0 || st.Behind != 2 {
		t.Errorf("c1: %+v", st)
	}

	// A commit that is not on the mainline.
	e.repo.Checkout(h.side, false)
	if st, _ := e.repo.Status(); st.Behind != -1 || st.OnMainline {
		t.Errorf("side: %+v", st)
	}
	if err := e.repo.Checkout(pkgman.Strings_Repeat("ab", 20), false); err == nil || err.ID != "gitman.checkout_failed" {
		t.Errorf("unknown commit: %v", err)
	}
}

func TestFetch(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	e.repo.Ensure(ctx())
	if err := e.repo.Fetch(ctx()); err != nil {
		t.Errorf("up to date: %v", err)
	}
	next := e.src.release(t, "0.2.0")
	if err := e.repo.Fetch(ctx()); err != nil {
		t.Fatal(err)
	}
	if rev, _ := e.repo.NewestRelease(); rev.Hash != next || pkgman.Strings_Join(rev.Tags, "") != "v0.2.0" {
		t.Errorf("newest %+v", rev)
	}
	// A tag moved on the source is moved here too.
	e.src.r.DeleteTag("v0.2.0")
	first, _ := e.repo.ResolveRevision("v0.1.0")
	e.src.tag(t, "v0.2.0", first.Hash, false)
	e.repo.Fetch(ctx())
	if rev, _ := e.repo.ResolveRevision("v0.2.0"); rev.Hash != first.Hash {
		t.Error("moved tag not fetched")
	}

	e.src.offline(t)
	err := e.repo.Fetch(ctx())
	wantID(t, err, "gitman.fetch_failed")
	if err.Args["url"] != e.src.url || err.Args["reason"] == "" {
		t.Errorf("args %v", err.Args)
	}
}

func TestDownloadError(t *testing.T) {
	url := "https://example.com/db.git"
	cases := []struct {
		err    error
		reason string
		cause  bool
	}{
		{pkgman.Context_Canceled, "stopped", false},
		{&pkgman.Net_DNSError{Name: "example.com", Err: "no such host"}, `the host "example.com" could not be found (no network, or DNS is down)`, true},
		{pkgman.Git_transport_ErrRepositoryNotFound, "the repository was not found", true},
		{pkgman.Git_transport_ErrAuthRequired, "the repository asks for a login, but it must be public", true},
		{pkgman.Git_transport_ErrEmptyRemote, "the repository is empty", true},
		{pkgman.Syscall_ECONNREFUSED, "the connection was refused", true},
		{pkgman.Errors_New("odd failure"), "odd failure", false},
	}
	for _, c := range cases {
		e := downloadError(url, c.err)
		if e.ID != "gitman.download_failed" || e.Args["url"] != url || e.Args["reason"] != c.reason || (e.Cause != nil) != c.cause {
			t.Errorf("%v: %v %v", c.err, e.Args, e.Cause)
		}
	}
}

func TestRemove(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	e.repo.Ensure(ctx())
	e.repo.Head()
	e.repo.Remove()
	if exists(e.dbDir) {
		t.Error("not removed")
	}
	_, err := e.repo.Head()
	wantID(t, err, "gitman.no_db")
}

func TestNoMainline(t *testing.T) {
	e := newEnv(t)
	e.src.release(t, "0.1.0")
	e.repo.Ensure(ctx())
	r := NewRepo(e.dbDir, e.src.url, "stable", managed)
	_, err := r.NewestRelease()
	wantID(t, err, "gitman.no_mainline")
	if err.Args["branch"] != "stable" {
		t.Errorf("args %v", err.Args)
	}
	e.m.Repo = r
	_, err = e.m.Update(ctx())
	wantID(t, err, "gitman.fetch_failed")
}
