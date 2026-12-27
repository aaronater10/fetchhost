package dbman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestLoadGood(t *testing.T) {
	db := newSet(t).mustLoad(t, false)
	if db.Platform != "linux" || len(db.Warnings) != 0 {
		t.Errorf("%v %v", db.Platform, warnings(db))
	}
	want := Versions{Commands: "1.2.0", Alias: "1.1.0", OS: "1.0.0"}
	if db.Versions() != want {
		t.Errorf("versions %+v", db.Versions())
	}
	for _, name := range []string{"df", "du", "inodes", "winonly", "solo", "uptime", "ip", "ipaddr", "disk"} {
		if db.Resolve(name).Kind != CommandKind {
			t.Errorf("%s not loaded", name)
		}
	}
}

func TestLoadPlatform(t *testing.T) {
	s := newSet(t)
	s.write(t)
	o := s.options(false)
	o.Platform = "darwin"
	_, err := Load(o)
	wantID(t, err, "dbman.platform_unsupported")
	if err.Args["platform"] != "darwin" {
		t.Errorf("args %v", err.Args)
	}
	err = Validate(o, Files{})
	wantID(t, err, "dbman.platform_unsupported")
}

func TestLoadIntegrityHook(t *testing.T) {
	s := newSet(t)
	s.write(t)
	o := s.options(false)
	var got string
	refuse := models.NewAppError("dbman.integrity_failed", nil).With("file", "alias.fhdb")
	o.Integrity = func(dir string) *models.AppError { got = dir; return refuse }
	if _, err := Load(o); err != refuse || got != s.dbDir {
		t.Errorf("refused: %v %q", err, got)
	}
	o.Integrity = func(string) *models.AppError { return nil }
	if _, err := Load(o); err != nil {
		t.Errorf("passed: %v", err)
	}
	// The check runs before any file is read.
	o.DBDir = pkgman.Path_filepath_Join(t.TempDir(), "none")
	o.Integrity = func(string) *models.AppError { return refuse }
	if _, err := Load(o); err != refuse {
		t.Errorf("before reading: %v", err)
	}
}

func TestLoadMissingFiles(t *testing.T) {
	for _, name := range []string{testFiles.Commands, testFiles.Alias, testFiles.OSLinux} {
		s := newSet(t)
		switch name {
		case testFiles.Commands:
			s.commands = nil
		case testFiles.Alias:
			s.alias = nil
		default:
			s.os = nil
		}
		_, err := s.load(t, false)
		wantID(t, err, "dbman.file_missing")
		if err.Args["file"] != name {
			t.Errorf("args %v", err.Args)
		}
	}
	// Missing custom files are fine.
	s := newSet(t)
	db := s.mustLoad(t, true)
	if len(db.Warnings) != 0 || db.Versions().CustomCommands != "" {
		t.Errorf("%v", warnings(db))
	}
	// A custom file that cannot be read is an error.
	s.write(t)
	pkgman.OS_Mkdir(pkgman.Path_filepath_Join(s.customDir, testFiles.CustomOSLinux), 0o755)
	_, err := Load(s.options(true))
	wantID(t, err, "dbman.file_missing")
	pkgman.OS_Remove(pkgman.Path_filepath_Join(s.customDir, testFiles.CustomOSLinux))
	pkgman.OS_Mkdir(pkgman.Path_filepath_Join(s.customDir, testFiles.CustomCommands), 0o755)
	_, err = Load(s.options(true))
	wantID(t, err, "dbman.file_missing")
}

func TestReadFile(t *testing.T) {
	dir := t.TempDir()
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, "a"), []byte("x"), 0o644)
	if data, err := readFile(dir, "a", true); err != nil || string(data) != "x" {
		t.Errorf("a: %q %v", data, err)
	}
	if data, err := readFile(dir, "none", false); err != nil || data != nil {
		t.Errorf("optional: %v", err)
	}
	_, err := readFile(dir, "none", true)
	wantID(t, err, "dbman.file_missing")
	pkgman.OS_Mkdir(pkgman.Path_filepath_Join(dir, "sub"), 0o755)
	_, err = readFile(dir, "sub", false)
	wantID(t, err, "dbman.file_missing")
}

func TestLoadCustomOff(t *testing.T) {
	// With LoadCustom false the custom files are never read, so broken ones
	// do no harm.
	s := newSet(t)
	s.customCmds, s.customOS = []byte("broken"), []byte("{")
	db := s.mustLoad(t, false)
	if len(db.Warnings) != 0 || db.Versions().CustomCommands != "" || db.Resolve("load").Kind != NotFound {
		t.Errorf("%v", warnings(db))
	}
}

func TestHeaderChecks(t *testing.T) {
	type edit func(o obj)
	headerCases := map[string]edit{
		"no schema":              func(o obj) { delete(o, "db_schema") },
		"schema text":            func(o obj) { o["db_schema"] = "2" },
		"schema zero":            func(o obj) { o["db_schema"] = 0 },
		"no min app":             func(o obj) { delete(o, "min_app_version") },
		"bad min app":            func(o obj) { o["min_app_version"] = "abc" },
		"long min app":           func(o obj) { o["min_app_version"] = "1.0.0.x" },
		"min app number":         func(o obj) { o["min_app_version"] = 1 },
		"two version keys":       func(o obj) { o["other_db_version"] = "1.0.0" },
		"bad content version":    func(o obj) { setVersion(o, "one") },
		"content version number": func(o obj) { setVersion(o, 1) },
		"no content version":     func(o obj) { setVersion(o, nil) },
	}
	for _, file := range []string{testFiles.Commands, testFiles.Alias, testFiles.OSLinux} {
		for name, change := range headerCases {
			s, o := oneFile(t, file)
			change(o)
			s.set(t, file, o)
			_, err := s.load(t, false)
			if err == nil || err.ID != "dbman.invalid_field" || err.Args["file"] != file || err.Args["field"] != "header" {
				t.Errorf("%s %s: %v %v", file, name, err, argsOf(err))
			}
		}
		// The schema range: 2 and 3 are read, 1 and 4 are not.
		for schema, id := range map[int]string{1: "dbman.schema_too_old", 2: "", 3: "", 4: "dbman.schema_too_new"} {
			s, o := oneFile(t, file)
			o["db_schema"] = schema
			s.set(t, file, o)
			_, err := s.load(t, false)
			if id == "" && err != nil || id != "" && (err == nil || err.ID != id || err.Args["file"] != file) {
				t.Errorf("%s schema %d: %v %v", file, schema, err, argsOf(err))
			}
		}
		// A file that needs a newer app names the version.
		s, o := oneFile(t, file)
		o["min_app_version"] = "0.2.0"
		s.set(t, file, o)
		_, err := s.load(t, false)
		wantID(t, err, "dbman.schema_too_new")
		if err.Args["needed"] != "0.2.0" || err.Args["current"] != "0.1.0" || err.Args["file"] != file {
			t.Errorf("%s: %v", file, err.Args)
		}
		// The same version as the app is fine, and a development build reads
		// any version of a known schema.
		o["min_app_version"] = "0.1.0"
		s.set(t, file, o)
		if _, err := s.load(t, false); err != nil {
			t.Errorf("%s equal: %v", file, err)
		}
		o["min_app_version"] = "9.0.0"
		s.set(t, file, o)
		s.write(t)
		opts := s.options(false)
		opts.AppVersion = models.DevAppVersion
		if _, err := Load(opts); err != nil {
			t.Errorf("%s dev build: %v", file, err)
		}
	}
	// A file that is not JSON at all.
	s := newSet(t)
	s.alias = []byte("not json")
	_, err := s.load(t, false)
	wantID(t, err, "dbman.invalid_field")
}

// oneFile returns a set and the decoded contents of one of its files.
func oneFile(t *testing.T, file string) (*dbSet, obj) {
	t.Helper()
	s := newSet(t)
	switch file {
	case testFiles.Commands:
		return s, managedCommands()
	case testFiles.Alias:
		return s, managedAlias()
	}
	return s, managedOS()
}

func (s *dbSet) set(t *testing.T, file string, o obj) {
	t.Helper()
	switch file {
	case testFiles.Commands:
		s.commands = js(t, o)
	case testFiles.Alias:
		s.alias = js(t, o)
	case testFiles.OSLinux:
		s.os = js(t, o)
	case testFiles.CustomCommands:
		s.customCmds = js(t, o)
	case testFiles.CustomOSLinux:
		s.customOS = js(t, o)
	}
}

// setVersion sets or removes the *_db_version key.
func setVersion(o obj, v any) {
	for k := range o {
		if pkgman.Strings_HasSuffix(k, "_db_version") {
			if v == nil {
				delete(o, k)
			} else {
				o[k] = v
			}
		}
	}
}

func TestValidate(t *testing.T) {
	s := newSet(t)
	o := s.options(false)
	f := Files{Commands: s.commands, Alias: s.alias, OS: s.os}
	if err := Validate(o, f); err != nil {
		t.Fatal(err)
	}
	// Validate reads nothing from disk.
	if _, err := pkgman.OS_Stat(pkgman.Path_filepath_Join(s.dbDir, testFiles.Commands)); err == nil {
		t.Error("files were written")
	}
	f.Alias = []byte(`{"alias_db_version": "1.0.0", "db_schema": 2, "min_app_version": "0.1.0", "alias_cmds": {"Quick": {"help": "x", "commands": {"x": {"help": "x", "run": ["nope"]}}}}}`)
	wantField(t, Validate(o, f), testFiles.Alias, "alias_cmds.Quick.commands.x.run[0]")
	err := Validate(o, Files{})
	wantID(t, err, "dbman.invalid_field")
	// Custom contents are checked too.
	f = Files{Commands: s.commands, Alias: s.alias, OS: s.os, CustomCommands: js(t, customCommands()), CustomOS: js(t, customOS())}
	if err := Validate(o, f); err != nil {
		t.Errorf("custom: %v", err)
	}
}

func TestClaimUnique(t *testing.T) {
	// Names are shared by commands, parents, aliases and internal commands.
	cases := map[string]func(c, a obj){
		"command and alias": func(c, a obj) { at(a, "alias_cmds", "Quick", "commands")["df"] = obj{"help": "x", "run": []any{"du"}} },
		"parent and command": func(c, a obj) {
			at(c, "fetchhost_cmds", "System")["parent"] = obj{"name": "df", "help": "x"}
		},
		"two commands": func(c, a obj) {
			at(c, "fetchhost_cmds", "System", "commands")["df"] = obj{"help": "x", "os_cmd": obj{"linux": []any{"disk_df"}}}
		},
		"command and internal": func(c, a obj) {
			at(c, "fetchhost_cmds", "System", "commands")["help"] = obj{"help": "x", "os_cmd": obj{"linux": []any{"disk_df"}}}
		},
		"parent and internal": func(c, a obj) {
			at(c, "fetchhost_cmds", "System")["parent"] = obj{"name": "update", "help": "x"}
		},
		"alias and internal": func(c, a obj) {
			at(a, "alias_cmds", "Quick", "commands")["version"] = obj{"help": "x", "run": []any{"du"}}
		},
		"alias in two groups": func(c, a obj) {
			at(a, "alias_cmds")["More"] = obj{"help": "x", "commands": obj{"up": obj{"help": "x", "run": []any{"du"}}}}
		},
	}
	for name, change := range cases {
		s := newSet(t)
		c, a := managedCommands(), managedAlias()
		change(c, a)
		s.commands, s.alias = js(t, c), js(t, a)
		_, err := s.load(t, false)
		if err == nil || err.ID != "dbman.name_collision" {
			t.Errorf("%s: %v %v", name, err, argsOf(err))
		}
	}
	// A format name is refused by its own rule.
	for _, name := range []string{"json", "toml", "raw-df", "csv-x"} {
		s := newSet(t)
		c := managedCommands()
		at(c, "fetchhost_cmds", "System", "commands")[name] = obj{"help": "x", "os_cmd": obj{"linux": []any{"disk_df"}}}
		s.commands = js(t, c)
		_, err := s.load(t, false)
		wantField(t, err, testFiles.Commands, "fetchhost_cmds.System.commands."+name)
	}
	b := &builder{names: map[string]string{}}
	if b.claim("a", "first") != nil {
		t.Error("first claim")
	}
	err := b.claim("a", "second")
	wantID(t, err, "dbman.name_collision")
	if err.Args["name"] != "a" || err.Args["where"] != "first and second" {
		t.Errorf("args %v", err.Args)
	}
}

func TestSkipAndReason(t *testing.T) {
	cases := []struct {
		err  *models.AppError
		want string
	}{
		{invalid("f", "a.b", "bad thing"), "a.b: bad thing"},
		{models.NewAppError("dbman.invalid_field", nil).With("field", "header"), "invalid field header"},
		{models.NewAppError("dbman.name_collision", nil).With("name", "df").With("where", "x and y"), `the name "df" is already used (x and y)`},
		{models.NewAppError("dbman.schema_too_new", nil).With("needed", "0.3.0"), "it needs fetchhost 0.3.0 or newer"},
		{models.NewAppError("dbman.schema_too_old", nil), "its db_schema is too old"},
		{models.NewAppError("dbman.file_missing", nil), "dbman.file_missing"},
	}
	b := &builder{db: &DB{}}
	for _, c := range cases {
		if got := reasonOf(c.err); got != c.want {
			t.Errorf("reasonOf(%s) = %q", c.err.ID, got)
		}
		b.skip("name", "file.fhdb", c.err)
	}
	if len(b.db.Warnings) != len(cases) {
		t.Fatalf("%d warnings", len(b.db.Warnings))
	}
	w := b.db.Warnings[0]
	if w.ID != "dbman.custom_skipped" || w.Args["name"] != "name" || w.Args["file"] != "file.fhdb" || w.Args["reason"] != "a.b: bad thing" {
		t.Errorf("warning %v", w.Args)
	}
}

func TestSorted(t *testing.T) {
	if got := sorted(map[string]int{"b": 1, "a": 2, "C": 3}); pkgman.Strings_Join(got, ",") != "C,a,b" {
		t.Errorf("%v", got)
	}
	if got := sorted(map[string]bool{}); len(got) != 0 {
		t.Error("empty")
	}
}
