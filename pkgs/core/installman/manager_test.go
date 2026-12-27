package installman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// fakeSource is a release list held in memory.
type fakeSource struct {
	list  []models.AppRelease
	err   *models.AppError
	calls int
}

func (f *fakeSource) Releases(pkgman.Context_Context) ([]models.AppRelease, *models.AppError) {
	f.calls++
	return f.list, f.err
}

func (f *fakeSource) Download(pkgman.Context_Context, models.ReleaseAsset, pkgman.IO_Writer, int64) *models.AppError {
	return models.NewAppError("installman.download_failed", nil)
}

func rels(versions ...string) []models.AppRelease {
	var out []models.AppRelease
	for _, v := range versions {
		pre := false
		if pkgman.Strings_HasPrefix(v, "!") { // marked as a pre-release by the source
			v, pre = v[1:], true
		}
		out = append(out, models.AppRelease{Version: v, Tag: "v" + v, Prerelease: pre})
	}
	return out
}

func versionsOf(list []models.AppRelease) string {
	var vs []string
	for _, r := range list {
		vs = append(vs, r.Version)
	}
	return pkgman.Strings_Join(vs, ",")
}

func TestReleases(t *testing.T) {
	src := &fakeSource{list: rels("0.2.0", "0.10.0", "junk", "v0.3.0", "0.1.0-dev.1", "")}
	m := &Manager{Root: t.TempDir(), Source: src}
	list, err := m.Releases(ctx())
	if err != nil {
		t.Fatal(err)
	}
	if got := versionsOf(list); got != "0.10.0,0.2.0,0.1.0-dev.1" {
		t.Errorf("got %s", got)
	}
	m.Releases(ctx())
	if src.calls != 1 {
		t.Errorf("the list was read %d times in one run", src.calls)
	}

	// A failed read is not kept.
	bad := &fakeSource{err: models.NewAppError("installman.rate_limited", nil)}
	m = &Manager{Root: t.TempDir(), Source: bad}
	_, err = m.Releases(ctx())
	wantID(t, err, "installman.rate_limited")
	bad.err, bad.list = nil, rels("0.2.0")
	if list, err := m.Releases(ctx()); err != nil || versionsOf(list) != "0.2.0" {
		t.Errorf("after a failure: %v %v", list, err)
	}
}

func TestNewest(t *testing.T) {
	m := &Manager{Root: t.TempDir(), Running: "0.1.0",
		Source: &fakeSource{list: rels("0.2.0", "!0.3.0", "0.4.0-rc.1", "release-1", "0.1.0")}}
	if v, err := m.Newest(ctx()); err != nil || v != "0.2.0" {
		t.Errorf("Newest = %q %v, want 0.2.0", v, err)
	}

	m = &Manager{Root: t.TempDir(), Source: &fakeSource{list: rels("!0.3.0", "0.4.0-rc.1")}}
	_, err := m.Newest(ctx())
	wantID(t, err, "installman.no_releases")

	m = &Manager{Root: t.TempDir(), Source: &fakeSource{err: models.NewAppError("installman.api_bad", nil)}}
	_, err = m.Newest(ctx())
	wantID(t, err, "installman.api_bad")
}

func TestNewestOlderThanRunning(t *testing.T) {
	needShell(t)
	// Newest only reports the newest stable release. Deciding not to move
	// down is the update command's job; Install never switches.
	key := newKey(t)
	m, rel := newManager(t, key)
	install(t, m, "0.3.0", "0.3.0", "")
	setCurrent(t, m, "0.3.0")
	m.Running = "0.3.0"
	publish(t, rel, key, release{version: "0.2.0"})
	if v, err := m.Newest(ctx()); err != nil || v != "0.2.0" {
		t.Fatalf("Newest = %q %v", v, err)
	}
	if err := m.Install(ctx(), "0.2.0"); err != nil {
		t.Fatal(err)
	}
	if got := readLink(t, m); got != "0.3.0" {
		t.Errorf("current moved down to %s", got)
	}
}

func TestPrevious(t *testing.T) {
	needShell(t)
	m, _ := newManager(t, newKey(t))
	for _, v := range []string{"0.1.0", "0.2.0", "0.3.0", "0.4.0"} {
		install(t, m, v, v, "")
	}
	setCurrent(t, m, "0.3.0")
	m.Source = &fakeSource{err: models.NewAppError("installman.download_failed", nil)}
	// An installed lower version is used without asking the source.
	if v, err := m.Previous(ctx()); err != nil || v != "0.2.0" {
		t.Errorf("Previous = %q %v, want 0.2.0", v, err)
	}

	// An installed pre-release counts too.
	m, _ = newManager(t, newKey(t))
	install(t, m, "0.2.0", "0.2.0", "")
	install(t, m, "0.2.0-dev.4", "0.2.0-dev.4", "")
	setCurrent(t, m, "0.2.0")
	if v, err := m.Previous(ctx()); err != nil || v != "0.2.0-dev.4" {
		t.Errorf("Previous = %q %v, want the installed pre-release", v, err)
	}

	// Otherwise the next lower stable release.
	m, _ = newManager(t, newKey(t))
	install(t, m, "0.2.0", "0.2.0", "")
	setCurrent(t, m, "0.2.0")
	m.Source = &fakeSource{list: rels("0.3.0", "0.2.0", "0.1.9-dev.1", "!0.1.8", "0.1.5", "0.1.7")}
	if v, err := m.Previous(ctx()); err != nil || v != "0.1.7" {
		t.Errorf("Previous = %q %v, want 0.1.7", v, err)
	}

	m.Source, m.listed = &fakeSource{list: rels("0.3.0", "!0.1.0")}, false
	_, err := m.Previous(ctx())
	wantID(t, err, "installman.no_older")
}

func TestFind(t *testing.T) {
	needShell(t)
	m, _ := newManager(t, newKey(t))
	install(t, m, "0.1.5", "0.1.5", "")
	m.Source = &fakeSource{list: rels("0.2.0", "!0.3.0-dev.1", "0.4.0-rc.1")}
	for spec, want := range map[string]string{
		"0.2.0": "0.2.0", "v0.2.0": "0.2.0", " v0.2.0 ": "0.2.0",
		"0.3.0-dev.1": "0.3.0-dev.1", "v0.4.0-rc.1": "0.4.0-rc.1",
		"0.1.5": "0.1.5", // installed, not published
	} {
		if v, err := m.Find(ctx(), spec); err != nil || v != want {
			t.Errorf("Find(%q) = %q %v, want %s", spec, v, err, want)
		}
	}
	for _, spec := range []string{"junk", "", "1.2", "v", "0.2.0+x", "0.2"} {
		_, err := m.Find(ctx(), spec)
		wantID(t, err, "installman.bad_version")
	}
	// A pre-release is found only by its exact version.
	for _, spec := range []string{"0.3.0", "0.3.0-dev", "0.9.0"} {
		_, err := m.Find(ctx(), spec)
		wantID(t, err, "installman.not_found")
	}
}

func TestBreaking(t *testing.T) {
	needShell(t)
	key := newKey(t)
	m, rel := newManager(t, key)
	m.NavBreak = []string{"v0.5.0"}
	install(t, m, "0.2.0", "0.2.0", `{"breaking": true, "note": "saved note"}`)
	install(t, m, "0.3.0", "0.3.0", "")
	publish(t, rel, key, release{version: "0.4.0", breaking: `{"breaking": true, "note": "signed note"}`})
	publish(t, rel, key, release{version: "0.6.0", badSig: true})

	cases := map[string]models.BreakingInfo{
		"0.5.0": {Breaking: true, Note: "listed in the app's breaking versions"},
		"0.2.0": {Breaking: true, Note: "saved note"},
		"0.3.0": {},
		"0.4.0": {Breaking: true, Note: "signed note"},
	}
	for v, want := range cases {
		if got, err := m.Breaking(ctx(), v); err != nil || got != want {
			t.Errorf("Breaking(%s) = %+v %v, want %+v", v, got, err, want)
		}
	}
	_, err := m.Breaking(ctx(), "0.6.0")
	wantID(t, err, "installman.signature_bad")
	_, err = m.Breaking(ctx(), "0.9.0")
	wantID(t, err, "installman.not_found")
	if left := entries(t, pkgman.Path_filepath_Join(m.Root, tmpDirName)); len(left) != 0 {
		t.Errorf("tmp/ holds %v", left)
	}
}

// listLines turns the version table into "version: state" lines.
func listLines(text string) []string {
	var out []string
	for _, line := range pkgman.Strings_Split(text, "\n") {
		f := pkgman.Strings_Fields(line)
		if len(f) > 1 && f[0] != "Switch" && f[0] != "Could" {
			out = append(out, f[0]+": "+pkgman.Strings_Join(f[1:], " "))
		} else {
			out = append(out, line)
		}
	}
	return out
}

func TestList(t *testing.T) {
	needShell(t)
	key := newKey(t)
	m, rel := newManager(t, key)
	install(t, m, "0.1.0", "0.1.0", "")
	install(t, m, "0.2.0", "0.2.0", `{"breaking": true, "note": "saved note"}`)
	setCurrent(t, m, "0.1.0")
	publish(t, rel, key, release{version: "0.2.0"})
	publish(t, rel, key, release{version: "0.3.0", breaking: `{"breaking": true, "note": "new DB format"}`})
	publish(t, rel, key, release{version: "0.4.0-dev.1"})
	publish(t, rel, key, release{version: "0.5.0", badSig: true})

	text, err := m.List(ctx())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"VERSION: STATE",
		"0.5.0: available, breaking info not verified",
		"0.4.0-dev.1: available, pre-release",
		"0.3.0: available, breaking: new DB format",
		"0.2.0: installed, breaking: saved note",
		"0.1.0: installed, current",
		"Switch with: fh version-switch <version>",
	}
	if got := listLines(text); pkgman.Strings_Join(got, "\n") != pkgman.Strings_Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", text, pkgman.Strings_Join(want, "\n"))
	}
}

func TestListOffline(t *testing.T) {
	needShell(t)
	m, _ := newManager(t, newKey(t))
	install(t, m, "0.1.0", "0.1.0", "")
	setCurrent(t, m, "0.1.0")
	m.Source = &fakeSource{err: models.NewAppError("installman.download_failed", nil).With("host", "example.com").With("reason", "it took too long")}
	text, err := m.List(ctx())
	if err != nil {
		t.Fatal(err)
	}
	lines := listLines(text)
	if len(lines) != 4 || lines[1] != "0.1.0: installed, current" ||
		!pkgman.Strings_HasPrefix(lines[3], "Could not check for published versions (") ||
		!pkgman.Strings_HasSuffix(lines[3], "), so only installed versions are listed.") {
		t.Errorf("got:\n%s", text)
	}

	// Nothing installed and nothing published.
	m, _ = newManager(t, newKey(t))
	if text, err := m.List(ctx()); err != nil || text != "No app versions found." {
		t.Errorf("empty list: %q %v", text, err)
	}
}
