package main

import (
	"testing"

	"fetchhost/build/signkit"
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/boot"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

var quiet = &pkgman.Strings_Builder{}

func join(parts ...string) string { return pkgman.Path_filepath_Join(parts...) }

func testConf(t *testing.T) models.Conf {
	t.Helper()
	data, err := pkgman.OS_ReadFile("../../conf/fetchhost.conf")
	if err != nil {
		t.Fatal(err)
	}
	c, cerr := boot.ParseConf(data)
	if cerr != nil {
		t.Fatal(cerr)
	}
	return c
}

const head = `"db_schema": 1, "min_app_version": "0.1.0"`

func goodFiles() map[string]string {
	return map[string]string{
		"fetchhost.fhdb": `{"fetchhost_db_version": "0.2.0", ` + head + `, "fetchhost_cmds": {"System": {"help": "System",
			"commands": {"system-uptime": {"help": "Uptime", "os_cmd": {"linux": ["system_uptime"]}}}}}}`,
		"alias.fhdb":            `{"alias_db_version": "0.1.0", ` + head + `, "alias_cmds": {}}`,
		"os_linux.fhdb":         `{"linux_db_version": "0.1.0", ` + head + `, "linux_cmds": {"system_uptime": {"cmd": "uptime", "header": "Uptime"}}}`,
		"custom_fetchhost.fhdb": `{"disclaimer": ["x"], "fetchhost_db_version": "0.1.0", ` + head + `, "fetchhost_cmds": {}}`,
		"custom_os_linux.fhdb":  `{"disclaimer": ["x"], "linux_db_version": "0.1.0", ` + head + `, "linux_cmds": {}}`,
	}
}

func writeDB(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := pkgman.OS_WriteFile(join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func newKey(t *testing.T) (string, pkgman.Crypto_ed25519_PrivateKey) {
	t.Helper()
	pub, priv, err := pkgman.Crypto_ed25519_GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return signkit.Encode(pub), priv
}

func TestCheck(t *testing.T) {
	c := testConf(t)
	db, err := check(writeDB(t, goodFiles()), c)
	if err != nil || db.version != "0.2.0" || db.minApp != "0.1.0" || len(db.files) != 3 {
		t.Fatalf("%+v %v", db, err)
	}
	replace := func(name, old, new string) func(map[string]string) {
		return func(f map[string]string) { f[name] = pkgman.Strings_Replace(f[name], old, new, 1) }
	}
	for name, edit := range map[string]func(map[string]string){
		"missing file":     func(f map[string]string) { delete(f, "alias.fhdb") },
		"missing template": func(f map[string]string) { delete(f, "custom_os_linux.fhdb") },
		"danger":           replace("os_linux.fhdb", `"uptime"`, `"rm -rf /tmp/x"`),
		"unknown OS id":    replace("os_linux.fhdb", `system_uptime`, `system_other`),
		"unknown key":      replace("fetchhost.fhdb", `"help"`, `"halp"`),
		"internal name":    replace("fetchhost.fhdb", `system-uptime`, `install`),
		"schema":           replace("fetchhost.fhdb", `"db_schema": 1`, `"db_schema": 2`),
		"bad template":     replace("custom_fetchhost.fhdb", `"fetchhost_cmds": {}`, `"fetchhost_cmds": {"X": {}}`),
		"version 0.2":      replace("fetchhost.fhdb", `"0.2.0"`, `"0.2"`),
		"version -dev":     replace("fetchhost.fhdb", `"0.2.0"`, `"0.2.0-dev.1"`),
		"version v":        replace("fetchhost.fhdb", `"0.2.0"`, `"v0.2.0"`),
		"not JSON":         func(f map[string]string) { f["alias.fhdb"] = "x" },
	} {
		f := goodFiles()
		edit(f)
		if _, err := check(writeDB(t, f), c); err == nil {
			t.Errorf("%s passed", name)
		}
	}
	// A link could point at anything, so it is refused.
	dir := writeDB(t, goodFiles())
	pkgman.OS_Rename(join(dir, "alias.fhdb"), join(dir, "real"))
	pkgman.OS_Symlink("real", join(dir, "alias.fhdb"))
	if _, err := check(dir, c); err == nil {
		t.Error("a linked file passed")
	}
}

func TestSign(t *testing.T) {
	c := testConf(t)
	pub, priv := newKey(t)
	other, _ := newKey(t)
	dir := writeDB(t, goodFiles())
	if err := sign(dir, c, priv, []string{other}, quiet); err == nil {
		t.Error("signed with a key the app does not trust")
	}
	if _, err := pkgman.OS_Lstat(join(dir, models.DBManifestFile)); err == nil {
		t.Error("a manifest was written")
	}
	if err := sign(dir, c, priv, []string{pub}, quiet); err != nil {
		t.Fatal(err)
	}

	manifest, _ := pkgman.OS_ReadFile(join(dir, models.DBManifestFile))
	sig, _ := pkgman.OS_ReadFile(join(dir, models.DBManifestSigFile))
	m, merr := models.ParseDBManifest(manifest, dbman.ManagedNames(c.General.Files))
	if merr != nil || m.DBVersion != "0.2.0" || m.Files["alias.fhdb"] != tools.SHA256Hex([]byte(goodFiles()["alias.fhdb"])) {
		t.Errorf("%+v %v", m, merr)
	}
	// Signing again changes nothing.
	if err := sign(dir, c, priv, []string{pub}, quiet); err != nil {
		t.Error(err)
	}
	if again, _ := pkgman.OS_ReadFile(join(dir, models.DBManifestSigFile)); string(again) != string(sig) {
		t.Error("the signature changed")
	}

	// The app's own check, as an installed copy runs it.
	state := t.TempDir()
	if err := tools.WriteDBRecord(state, manifest, sig, 0o700, 0o400); err != nil {
		t.Fatal(err)
	}
	accepted := func(key string) *models.AppError {
		return dbman.Integrity(state, c.General.Files, []string{key})(dir)
	}
	if err := accepted(pub); err != nil {
		t.Error(err)
	}
	if accepted(other) == nil {
		t.Error("another key passed")
	}
	for _, name := range dbman.ManagedNames(c.General.Files) {
		good, _ := pkgman.OS_ReadFile(join(dir, name))
		bad := append([]byte(nil), good...)
		bad[len(bad)/2] ^= 1
		pkgman.OS_WriteFile(join(dir, name), bad, 0o644)
		if err := accepted(pub); err == nil || err.ID != "dbman.integrity_failed" {
			t.Errorf("%s changed: %v", name, err)
		}
		pkgman.OS_WriteFile(join(dir, name), good, 0o644)
	}

	// A DB that does not pass is never signed.
	f := goodFiles()
	f["os_linux.fhdb"] = pkgman.Strings_Replace(f["os_linux.fhdb"], `"uptime"`, `"reboot"`, 1)
	bad := writeDB(t, f)
	if sign(bad, c, priv, []string{pub}, quiet) == nil {
		t.Error("signed a dangerous DB")
	}
	if _, err := pkgman.OS_Lstat(join(bad, models.DBManifestFile)); err == nil {
		t.Error("a manifest was written for a bad DB")
	}
}

func TestRun(t *testing.T) {
	dir := writeDB(t, goodFiles())
	if run([]string{"check", dir}, quiet) == nil {
		t.Error("ran outside the project folder")
	}
	t.Chdir("../..")
	t.Setenv(keyEnv, "")
	for cmd, want := range map[string]string{"check": "OK: DB 0.2.0, for fetchhost 0.1.0 or newer\n", "version": "0.2.0\n"} {
		var out pkgman.Strings_Builder
		if err := run([]string{cmd, dir}, &out); err != nil || out.String() != want {
			t.Errorf("%s: %q %v", cmd, out.String(), err)
		}
		if run([]string{cmd, t.TempDir()}, quiet) == nil {
			t.Errorf("%s passed an empty folder", cmd)
		}
	}
	for _, args := range [][]string{nil, {"check"}, {"nope", dir}, {"sign", dir}} { // sign has no key here
		if run(args, quiet) == nil {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestStep(t *testing.T) {
	dir := writeDB(t, goodFiles()) // 0.2.0
	t.Chdir("../..")
	old := join(t.TempDir(), "old")
	for text, ok := range map[string]bool{"0.1.0": true, "0.1.9": true, "0.2.0": false, "0.2.1": false, "0.0.9": false, "1.0.0": false, "x": false, "": false} {
		data := ""
		if text != "" {
			data = pkgman.Strings_Replace(goodFiles()["fetchhost.fhdb"], "0.2.0", text, 1)
		}
		pkgman.OS_WriteFile(old, []byte(data), 0o644)
		if err := run([]string{"step", dir, old}, quiet); (err == nil) != ok {
			t.Errorf("0.2.0 after %q: %v", text, err)
		}
	}
	if err := checkStep("0.1.0", nil, quiet); err != nil {
		t.Errorf("first: %v", err)
	}
	for _, args := range [][]string{{"step", dir}, {"step", dir, "/none"}, {"step", t.TempDir(), old}, {"check", dir, old}} {
		if run(args, quiet) == nil {
			t.Errorf("%v accepted", args)
		}
	}
	pkgman.OS_WriteFile(old, []byte("not JSON"), 0o644)
	if run([]string{"step", dir, old}, quiet) == nil {
		t.Error("a broken old file passed")
	}
}
