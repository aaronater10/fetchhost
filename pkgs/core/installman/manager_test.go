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
		"0.3.0": {Unknown: true}, // no saved file and no release to read it from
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
	install(t, m, "0.1.0", "0.1.0", `{"breaking": false, "note": ""}`)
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
	install(t, m, "0.1.0", "0.1.0", `{"breaking": false, "note": ""}`)
	install(t, m, "0.2.0", "0.2.0", "") // no saved file and no network
	setCurrent(t, m, "0.1.0")
	m.Source = &fakeSource{err: models.NewAppError("installman.download_failed", nil).With("host", "example.com").With("reason", "it took too long")}
	text, err := m.List(ctx())
	if err != nil {
		t.Fatal(err)
	}
	lines := listLines(text)
	if len(lines) != 5 || lines[1] != "0.2.0: installed, breaking: unknown" || lines[2] != "0.1.0: installed, current" ||
		!pkgman.Strings_HasPrefix(lines[4], "Could not check for published versions (") ||
		!pkgman.Strings_HasSuffix(lines[4], "), so only installed versions are listed.") {
		t.Errorf("got:\n%s", text)
	}

	// Nothing installed and nothing published.
	m, _ = newManager(t, newKey(t))
	if text, err := m.List(ctx()); err != nil || text != "No app versions found." {
		t.Errorf("empty list: %q %v", text, err)
	}
}

// writeSaved sets the breaking.json saved in an installed version's folder;
// "-" removes it.
func writeSaved(t *testing.T, m *Manager, v, data string) {
	t.Helper()
	path := m.appDir(v, models.AppBreakingFile)
	pkgman.OS_Remove(path)
	if data != "-" {
		if err := pkgman.OS_WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBreakingSavedFile(t *testing.T) {
	needShell(t)
	signed := `{"breaking": true, "note": "signed note"}`

	t.Run("good saved file is used without the release", func(t *testing.T) {
		m, _ := newManager(t, newKey(t))
		m.Source = &fakeSource{err: models.NewAppError("installman.download_failed", nil)}
		install(t, m, "0.2.0", "0.2.0", `{"breaking": false, "note": ""}`)
		install(t, m, "0.3.0", "0.3.0", `{"breaking": true, "note": "saved note"}`)
		if got, err := m.Breaking(ctx(), "0.2.0"); err != nil || got != (models.BreakingInfo{}) {
			t.Errorf("0.2.0: %+v %v", got, err)
		}
		if got, err := m.Breaking(ctx(), "0.3.0"); err != nil || got != (models.BreakingInfo{Breaking: true, Note: "saved note"}) {
			t.Errorf("0.3.0: %+v %v", got, err)
		}
	})

	for name, saved := range map[string]string{"missing": "-", "damaged": `{"breaking": tr`, "empty": ""} {
		t.Run(name+" file is read again from the release", func(t *testing.T) {
			key := newKey(t)
			m, rel := newManager(t, key)
			install(t, m, "0.2.0", "0.2.0", "")
			writeSaved(t, m, "0.2.0", saved)
			publish(t, rel, key, release{version: "0.2.0", breaking: signed})

			got, err := m.Breaking(ctx(), "0.2.0")
			if err != nil || got != (models.BreakingInfo{Breaking: true, Note: "signed note"}) {
				t.Fatalf("got %+v %v", got, err)
			}
			data, rerr := pkgman.OS_ReadFile(m.appDir("0.2.0", models.AppBreakingFile))
			info, perr := models.ParseBreaking(data)
			if rerr != nil || perr != nil || info != got {
				t.Errorf("re-saved file %q: %v %v", data, rerr, perr)
			}
			if mode := fileModeOf(t, m.appDir("0.2.0", models.AppBreakingFile)); mode != fileMode {
				t.Errorf("re-saved mode %o, want %o", mode, fileMode)
			}
			if left := entries(t, pkgman.Path_filepath_Join(m.Root, tmpDirName)); len(left) != 0 {
				t.Errorf("tmp/ holds %v", left)
			}
		})

		t.Run(name+" file with the release unavailable is unknown", func(t *testing.T) {
			key := newKey(t)
			for why, setup := range map[string]func(m *Manager, rel string){
				"offline": func(m *Manager, rel string) {
					m.Source = &fakeSource{err: models.NewAppError("installman.download_failed", nil)}
				},
				"not there":   func(m *Manager, rel string) {},
				"bad release": func(m *Manager, rel string) { publish(t, rel, key, release{version: "0.2.0", badSig: true}) },
			} {
				m, rel := newManager(t, key)
				install(t, m, "0.2.0", "0.2.0", "")
				writeSaved(t, m, "0.2.0", saved)
				setup(m, rel)
				got, err := m.Breaking(ctx(), "0.2.0")
				if err != nil || got != (models.BreakingInfo{Unknown: true}) {
					t.Errorf("%s: got %+v %v, want unknown", why, got, err)
				}
			}
		})
	}

	t.Run("a failed re-save still gives the result", func(t *testing.T) {
		key := newKey(t)
		m, rel := newManager(t, key)
		install(t, m, "0.2.0", "0.2.0", "")
		writeSaved(t, m, "0.2.0", "-")
		publish(t, rel, key, release{version: "0.2.0", breaking: signed})
		dir := m.appDir("0.2.0")
		pkgman.OS_Chmod(dir, 0o555)
		t.Cleanup(func() { pkgman.OS_Chmod(dir, 0o755) })
		if pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, "probe"), nil, 0o644) == nil {
			t.Skip("folder permissions are not enforced for this user")
		}
		got, err := m.Breaking(ctx(), "0.2.0")
		if err != nil || got != (models.BreakingInfo{Breaking: true, Note: "signed note"}) {
			t.Errorf("got %+v %v", got, err)
		}
	})

	t.Run("a version that is not installed is unchanged", func(t *testing.T) {
		key := newKey(t)
		m, rel := newManager(t, key)
		publish(t, rel, key, release{version: "0.4.0", badSig: true})
		_, err := m.Breaking(ctx(), "0.4.0")
		wantID(t, err, "installman.signature_bad")
		_, err = m.Breaking(ctx(), "0.5.0")
		wantID(t, err, "installman.not_found")
	})
}

func TestListUnknown(t *testing.T) {
	needShell(t)
	m, _ := newManager(t, newKey(t))
	install(t, m, "0.1.0", "0.1.0", `{"breaking": false, "note": ""}`)
	install(t, m, "0.2.0", "0.2.0", "")
	setCurrent(t, m, "0.1.0")
	text, err := m.List(ctx())
	if err != nil {
		t.Fatal(err)
	}
	lines := listLines(text)
	if len(lines) < 3 || lines[1] != "0.2.0: installed, breaking: unknown" || lines[2] != "0.1.0: installed, current" {
		t.Errorf("got:\n%s", text)
	}
}

func fileModeOf(t *testing.T, path string) pkgman.IO_fs_FileMode {
	t.Helper()
	info, err := pkgman.OS_Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}
