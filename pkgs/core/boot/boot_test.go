package boot

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/tools"
)

func TestInstallRootOf(t *testing.T) {
	for exe, want := range map[string]string{
		"/x/fh_client/app/0.1.0/fetchhost":      "/x/fh_client",
		"/x/fetchhost":                          "",
		"/x/app/fetchhost":                      "",
		"/x/fh_client/app/0.1.0/other":          "",
		"/x/fh_client/versions/0.1.0/fetchhost": "",
	} {
		if got := installRootOf(exe); got != want {
			t.Errorf("%s: %q", exe, got)
		}
	}
	exe, root, err := FindInstall() // the test program is not installed
	if err != nil || exe == "" || root != "" {
		t.Errorf("%q %q %v", exe, root, err)
	}
}

func TestFindRootRelease(t *testing.T) {
	// A release build that is not installed never becomes a development run.
	if err := findRoot(&Env{}, "/project", true); err == nil || err.ID != "installman.install_first" {
		t.Errorf("release: %v", err)
	}
	env := &Env{}
	if err := findRoot(env, "/project/", false); err != nil || env.Installed || env.RootDir != "/project" {
		t.Errorf("development: %+v %v", env, err)
	}
	for _, dir := range []string{"", "fetchhost"} {
		if err := findRoot(&Env{}, dir, false); err == nil || err.ID != "boot.dev_root" {
			t.Errorf("%q: %v", dir, err)
		}
	}
	// Init stops there, before it makes the user folder.
	home := t.TempDir()
	t.Setenv("HOME", home)
	if _, err := Init(Options{DevRoot: "/project", Release: true}); err == nil || err.ID != "installman.install_first" {
		t.Errorf("Init: %v", err)
	}
	if left, _ := pkgman.OS_ReadDir(home); len(left) != 0 {
		t.Error("the home folder was changed")
	}
}

func TestDevKeys(t *testing.T) {
	newKey := func() string {
		pub, _, err := pkgman.Crypto_ed25519_GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		return pkgman.Encoding_base64_StdEncoding.EncodeToString(pub)
	}
	app, db := newKey(), newKey()
	appCount, dbCount := len(tools.AppPublicKeys), len(tools.DBPublicKeys)
	keysOf := func(installed bool) (string, string) {
		env := &Env{Installed: installed}
		setKeys(env)
		return pkgman.Strings_Join(env.AppKeys, " "), pkgman.Strings_Join(env.DBKeys, " ")
	}
	builtApp, builtDB := pkgman.Strings_Join(tools.AppPublicKeys, " "), pkgman.Strings_Join(tools.DBPublicKeys, " ")

	t.Setenv(devAppKeyEnv, "")
	t.Setenv(devDBKeyEnv, "")
	if a, d := keysOf(false); a != builtApp || d != builtDB {
		t.Error("no override changed the keys")
	}
	t.Setenv(devAppKeyEnv, " "+app+"\n")
	t.Setenv(devDBKeyEnv, db)
	if a, d := keysOf(false); a != builtApp+" "+app || d != builtDB+" "+db {
		t.Errorf("development run: %s, %s", a, d)
	}
	if a, d := keysOf(true); a != builtApp || d != builtDB {
		t.Error("an installed copy used an override")
	}
	for _, bad := range []string{"nope", "c2hvcnQ=", app + "x"} {
		t.Setenv(devAppKeyEnv, bad)
		if a, _ := keysOf(false); a != builtApp {
			t.Errorf("%q was added", bad)
		}
	}
	if len(tools.AppPublicKeys) != appCount || len(tools.DBPublicKeys) != dbCount {
		t.Error("the built-in lists were changed")
	}
}

func TestParseConf(t *testing.T) {
	data, err := pkgman.OS_ReadFile("../../../conf/fetchhost.conf")
	if err != nil {
		t.Fatal(err)
	}
	c, cerr := ParseConf(data)
	if cerr != nil {
		t.Fatal(cerr, cerr.Cause)
	}
	if c.Updates.AppRepo != "aaronater10/fetchhost" || c.Updates.DB.RepoURL != "https://github.com/aaronater10/fetchhost-db.git" {
		t.Errorf("repos %+v", c.Updates)
	}
	if _, cerr := ParseConf([]byte("{}")); cerr == nil || cerr.ID != "boot.config_invalid" {
		t.Errorf("empty conf: %v", cerr)
	}
}

// A setting from a newer version does not stop the app, also when this
// version adds a missing setting to the same file.
func TestLoadUserConfUnknownSetting(t *testing.T) {
	data, err := pkgman.OS_ReadFile("../../../conf/fetchhost.conf")
	if err != nil {
		t.Fatal(err)
	}
	c, cerr := ParseConf(data)
	if cerr != nil {
		t.Fatal(cerr)
	}
	env := &Env{Conf: c, UserConfFile: pkgman.Path_filepath_Join(t.TempDir(), "user.conf")}
	env.Modes.File = 0o600
	text := `{"schema": 1, "settings": {"from_newer": 5, "max_targets": 7}, "accounts": {}}`
	if err := pkgman.OS_WriteFile(env.UserConfFile, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	loadUserConf(env)
	if env.UserConfErr != nil || env.Conf.Argman.MaxTargets != 7 {
		t.Fatalf("%v, max targets %d", env.UserConfErr, env.Conf.Argman.MaxTargets)
	}
	saved, _ := pkgman.OS_ReadFile(env.UserConfFile)
	for _, want := range []string{`"from_newer": 5`, `"terminal_title"`} {
		if !pkgman.Strings_Contains(string(saved), want) {
			t.Errorf("no %s in\n%s", want, saved)
		}
	}
}
