package dbman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

func TestManagedNames(t *testing.T) {
	if got := pkgman.Strings_Join(ManagedNames(testFiles), ","); got != "fetchhost.fhdb,alias.fhdb,os_linux.fhdb" {
		t.Errorf("%s", got)
	}
}

func TestFilesFrom(t *testing.T) {
	f := FilesFrom(testFiles, map[string][]byte{
		"fetchhost.fhdb": []byte("c"), "alias.fhdb": []byte("a"), "os_linux.fhdb": []byte("o"),
		"custom_fetchhost.fhdb": []byte("x"), "other": []byte("y"),
	})
	if string(f.Commands) != "c" || string(f.Alias) != "a" || string(f.OS) != "o" || f.CustomCommands != nil || f.CustomOS != nil {
		t.Errorf("%+v", f)
	}
	if f := FilesFrom(testFiles, nil); f.Commands != nil {
		t.Error("nil map")
	}
}

// managedMap is the managed test DB as CustomProblems takes it.
func managedMap(s *dbSet) map[string][]byte {
	return map[string][]byte{testFiles.Commands: s.commands, testFiles.Alias: s.alias, testFiles.OSLinux: s.os}
}

func TestCustomProblems(t *testing.T) {
	s := newSet(t)
	s.write(t)
	o := s.options(true)
	if p := CustomProblems(o, managedMap(s)); p != nil {
		t.Errorf("no custom files: %v", p)
	}
	s.withCustom(t).write(t)
	if p := CustomProblems(o, managedMap(s)); p != nil {
		t.Errorf("good: %v", p)
	}

	// The new managed DB takes custom names.
	next := newSet(t)
	c, os := managedCommands(), managedOS()
	cmds(c, "System")["load"] = obj{"help": "x", "os_cmd": obj{"linux": []any{"my_load"}}}
	osCmds(os)["my_load"] = obj{"cmd": "cat /proc/loadavg", "header": "x"}
	next.commands, next.os = js(t, c), js(t, os)
	want := `the custom command "load" now has the same name as one in the database|` +
		`the custom OS command "my_load" now has the same name as one in the database`
	if p := CustomProblems(o, managedMap(next)); pkgman.Strings_Join(p, "|") != want {
		t.Errorf("taken: %q", p)
	}

	// A managed section with the name a custom section is written with is
	// no clash, because the custom one is shown as Custom_<name>.
	same := newSet(t)
	sc := managedCommands()
	at(sc, "fetchhost_cmds")["Tools"] = obj{"help": "x", "commands": obj{"t1": obj{"help": "x", "os_cmd": obj{"linux": []any{"disk_df"}}}}}
	same.commands = js(t, sc)
	if p := CustomProblems(o, managedMap(same)); len(p) != 0 {
		t.Errorf("section written without the prefix: %q", p)
	}

	// A different schema.
	cc := customCommands()
	cc["db_schema"] = 3
	s.customCmds = js(t, cc)
	s.write(t)
	if p := CustomProblems(o, managedMap(s)); pkgman.Strings_Join(p, "|") != `"custom_fetchhost.fhdb" has db_schema 3, but the new "fetchhost.fhdb" has db_schema 2` {
		t.Errorf("schema: %q", p)
	}
	// A managed file with a bad header gives no schema problem.
	bad := managedMap(s)
	bad[testFiles.Commands] = []byte("{}")
	if p := CustomProblems(o, bad); len(p) != 0 {
		t.Errorf("bad managed: %q", p)
	}

	// A bad custom header.
	s.customCmds = []byte(`{"fetchhost_cmds": {}}`)
	s.write(t)
	if p := CustomProblems(o, managedMap(s)); pkgman.Strings_Join(p, "|") != `"custom_fetchhost.fhdb" has a bad header` {
		t.Errorf("header: %q", p)
	}
	// Broken JSON is only a header problem; the names are not read.
	s.customCmds, s.customOS = []byte("{"), []byte("{")
	s.write(t)
	if p := CustomProblems(o, managedMap(next)); len(p) != 2 {
		t.Errorf("broken: %q", p)
	}

	// A custom file that cannot be read.
	s.customCmds, s.customOS = nil, nil
	s.write(t)
	pkgman.OS_Mkdir(pkgman.Path_filepath_Join(s.customDir, testFiles.CustomOSLinux), 0o755)
	if p := CustomProblems(o, managedMap(s)); pkgman.Strings_Join(p, "|") != `"custom_os_linux.fhdb" could not be read` {
		t.Errorf("unreadable: %q", p)
	}
	pkgman.OS_Remove(pkgman.Path_filepath_Join(s.customDir, testFiles.CustomOSLinux))

	// When the new managed DB does not load, only header problems are given.
	s.withCustom(t).write(t)
	broken := managedMap(next)
	broken[testFiles.Alias] = []byte(`{"alias_db_version": "1.0.0", "db_schema": 2, "min_app_version": "0.1.0", "alias_cmds": {"x": {}}}`)
	if p := CustomProblems(o, broken); len(p) != 0 {
		t.Errorf("broken managed: %q", p)
	}
}
