package gitman

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestNewer(t *testing.T) {
	e := newEnv(t)
	if u, ok := e.m.Newer(); ok {
		t.Errorf("no DB: %+v", u)
	}
	e.src.release(t, "0.1.0")
	e.install(t)
	want := func(step, version, current, needs string) {
		t.Helper()
		e.reopen()
		u, ok := e.m.Newer()
		if ok != (version != "") || u != (models.DBUpdate{Version: version, Current: current, NeedsApp: needs}) {
			t.Errorf("%s: %+v %v", step, u, ok)
		}
	}
	fetch := func() {
		t.Helper()
		if err := e.m.Repo.Fetch(ctx()); err != nil {
			t.Fatal(err)
		}
	}
	want("newest", "", "", "")

	e.src.release(t, "0.2.0")
	want("not fetched yet", "", "", "")
	fetch()
	want("fetched", "v0.2.0", "v0.1.0", "")
	if _, err := e.m.Update(ctx()); err != nil {
		t.Fatal(err)
	}
	want("updated", "", "", "")
	if _, err := e.m.Rollback(ctx()); err != nil {
		t.Fatal(err)
	}
	want("rolled back", "v0.2.0", "v0.1.0", "")

	// A merge without a tag is not a release.
	e.src.merge(t, "0.3.0")
	fetch()
	want("merge", "v0.2.0", "v0.1.0", "")
	// One this app is too old for.
	e.src.commit(t, sign(t, dbFiles("0.3.0", "0.5.0", 1), "0.3.0", e.src.key), "v0.3.0")
	fetch()
	want("needs a newer app", "v0.3.0", "v0.1.0", "0.5.0")
	// One that db-update would refuse is not offered.
	e.src.commit(t, sign(t, dbFiles("0.4.0", "0.1.0", 1), "0.4.0", newKey(t)), "v0.4.0")
	fetch()
	want("bad signature", "", "", "")
}

// A server that never answers does not hold the run up.
func TestFetchStops(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	defer srv.Close()
	defer close(stop)
	dir := t.TempDir()
	r, err := pkgman.Git_PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateRemote(&pkgman.Git_config_RemoteConfig{Name: remoteName, URLs: []string{srv.URL + "/db.git"}}); err != nil {
		t.Fatal(err)
	}
	c, cancel := pkgman.Context_WithTimeout(ctx(), 200*pkgman.Time_Millisecond)
	defer cancel()
	start := pkgman.Time_Now()
	if err := NewRepo(dir, srv.URL+"/db.git", "main", managed).Fetch(c); err == nil {
		t.Error("no error")
	}
	if took := pkgman.Time_Since(start); took > 5*pkgman.Time_Second {
		t.Errorf("took %s", took)
	}
}
