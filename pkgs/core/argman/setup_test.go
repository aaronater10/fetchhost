package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/installman"
	"fetchhost/pkgs/core/menuman"
	"fetchhost/pkgs/core/models"
)

func TestEarly(t *testing.T) {
	cases := []struct {
		args         string
		notInstalled string // what a release build that is not installed does
		normal       string // what any other build does
	}{
		{"install", "install", "install"}, {"INSTALL", "INSTALL", "INSTALL"}, {"iNSTALL", "install", "install"},
		{"install /x/Y", "install:/x/Y", "install:/x/Y"},
		{"version", "version", ""}, {"help", "help", ""}, {"help install", "help:install", ""},
		{"", "refused", ""}, {"update", "refused", ""}, {"db-update", "refused", ""}, {"init", "refused", ""},
		{"uptime web1", "refused", ""}, {"version,help", "refused", ""}, {"install a b", "refused", ""},
		{"install -x", "refused", ""}, {"-install", "refused", ""}, {"version=1", "refused", ""},
	}
	cases[1].notInstalled, cases[1].normal = "refused", "" // a capital makes it a section name
	for _, c := range cases {
		for _, notInstalled := range []bool{true, false} {
			cmd, value, ok, err := Early(pkgman.Strings_Fields(c.args), notInstalled)
			got := ""
			switch {
			case err != nil:
				wantErrID(t, err, "installman.install_first")
				got = "refused"
			case ok:
				got = cmd.Name
				if value != "" {
					got += ":" + value
				}
			}
			want := c.normal
			if notInstalled {
				want = c.notInstalled
			}
			if got != want || err != nil && ok {
				t.Errorf("%q notInstalled=%v: %q, want %q", c.args, notInstalled, got, want)
			}
		}
	}
	if _, _, ok, err := Early([]string{""}, false); ok || err != nil {
		t.Error("empty argument")
	}
}

func wantErrID(t *testing.T, err *models.AppError, id string) {
	t.Helper()
	if err == nil || err.ID != id {
		t.Fatalf("got %v, want %s", err, id)
	}
}

// yesNo answers one y/n question.
type yesNo struct {
	yes    bool
	err    error
	prompt string
}

func (a *yesNo) AskYesNo(_ pkgman.Context_Context, prompt string) (bool, error) {
	a.prompt = prompt
	return a.yes, a.err
}
func (a *yesNo) AskLine(pkgman.Context_Context, string) (string, error) { panic("not asked") }
func (a *yesNo) AskSecret(pkgman.Context_Context, string) (models.Secret, error) {
	panic("not asked")
}

func TestRunInstall(t *testing.T) {
	if _, err := pkgman.OS_Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	exe := pkgman.Path_filepath_Join(t.TempDir(), "fetchhost")
	if err := pkgman.OS_WriteFile(exe, []byte("#!/bin/sh\necho 'fetchhost: 0.1.0'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	folder := pkgman.Path_filepath_Join(t.TempDir(), "it's new")
	cmd, _ := FindInternal("install")
	handler, _ := cmd.Handler()
	run := func(a *yesNo, value string) (string, *models.AppError) {
		return handler(HandlerInput{Value: value, AppVersion: "0.1.0", Ctx: pkgman.Context_Background(), Ask: a,
			Setup: &installman.Setup{Exe: exe, Version: "0.1.0"}})
	}
	absent := func(when string) {
		if _, err := pkgman.OS_Lstat(folder); err == nil {
			t.Errorf("%s: the folder was made", when)
		}
	}

	no := &yesNo{}
	_, err := run(no, folder)
	wantErrID(t, err, "argman.nothing_changed")
	if !pkgman.Strings_Contains(no.prompt, folder) || !pkgman.Strings_Contains(no.prompt, "0.1.0") {
		t.Errorf("prompt %q", no.prompt)
	}
	absent("no")
	_, err = run(&yesNo{err: models.NewAppError("tools.no_terminal", nil)}, folder)
	wantErrID(t, err, "argman.install_no_terminal")
	absent("no terminal")

	unasked := &yesNo{yes: true}
	_, err = run(unasked, pkgman.Path_filepath_Dir(exe))
	wantErrID(t, err, "installman.setup_folder_used")
	if unasked.prompt != "" {
		t.Error("asked about a folder it cannot use")
	}
	text, err := run(&yesNo{yes: true}, folder)
	if err != nil || text != menuman.Installed("0.1.0", folder) {
		t.Fatalf("%q %v", text, err)
	}
	if !pkgman.Strings_Contains(text, `"$PATH":'`) || !pkgman.Strings_Contains(text, `it'\''s new'`) || !pkgman.Strings_Contains(text, "fh init") {
		t.Errorf("text %s", text)
	}
	if _, serr := pkgman.OS_Stat(pkgman.Path_filepath_Join(folder, "fh")); serr != nil {
		t.Error(serr)
	}
	pkgman.OS_WriteFile(exe, []byte("#!/bin/sh\nexit 1\n"), 0o755)
	_, err = run(&yesNo{yes: true}, folder+"2")
	wantErrID(t, err, "installman.setup_failed")
	_, err = handler(HandlerInput{})
	wantErrID(t, err, "errman.internal")
}
