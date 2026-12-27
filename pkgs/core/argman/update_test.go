package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/gitman"
	"fetchhost/pkgs/core/installman"
	"fetchhost/pkgs/core/models"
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
