package dbman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

type obj = map[string]any

var testFiles = models.ConfFiles{
	Commands: "fetchhost.fhdb", Alias: "alias.fhdb", OSLinux: "os_linux.fhdb",
	CustomCommands: "custom_fetchhost.fhdb", CustomOSLinux: "custom_os_linux.fhdb",
}

// The app in these tests reads schemas 2 and 3.
var testSchema = models.SchemaRange{Min: 2, Max: 3}

var internalNames = []string{"help", "version", "update", "db-update", "json", "toml"}

func header(kind, version string) obj {
	return obj{"db_schema": 2, "min_app_version": "0.1.0", kind + "_db_version": version}
}

func with(base obj, more obj) obj {
	for k, v := range more {
		base[k] = v
	}
	return base
}

// The managed test DB.
func managedOS() obj {
	return with(header("linux", "1.0.0"), obj{"linux_cmds": obj{
		"disk_df":   obj{"cmd": "df -h", "header": "Disk usage"},
		"disk_du":   obj{"cmd": "du -sh /var", "header": "Var size", "elevate": true, "timeout_sec": 30},
		"up_uptime": obj{"cmd": "uptime", "header": "Uptime"},
		"up_who":    obj{"cmd": "who", "header": "Users", "elevate": false},
		"net_ip":    obj{"cmd": "ip addr", "header": "Addresses"},
	}})
}

func managedCommands() obj {
	return with(header("fetchhost", "1.2.0"), obj{
		"defaults": obj{"elevate": false, "err_match": []any{"not found"}, "timeout_sec": 10},
		"fetchhost_cmds": obj{
			"Disk": obj{"help": "Disk checks", "parent": obj{"name": "disk", "help": "Run every disk check"},
				"defaults": obj{"err_match_add": []any{"no such file"}, "elevate": true},
				"commands": obj{
					"df":      obj{"help": "Disk usage", "os_cmd": obj{"linux": []any{"disk_df"}}, "elevate": false, "usage": "fh df web1"},
					"du":      obj{"help": "Var size", "os_cmd": obj{"linux": []any{"disk_du"}}, "timeout_sec": 20},
					"inodes":  obj{"help": "Inodes", "os_cmd": obj{"linux": []any{"disk_df"}}, "parent_note": "Run df -i on its own"},
					"winonly": obj{"help": "Not on linux", "os_cmd": obj{"windows": []any{"win_disk"}}},
					"solo":    obj{"help": "Not in the parent", "os_cmd": obj{"linux": []any{"disk_df"}}, "in_parent": false, "hidden": true},
				}},
			"System": obj{"help": "System checks",
				"commands": obj{
					"uptime": obj{"help": "Uptime and users", "os_cmd": obj{"linux": []any{"up_uptime", "up_who"}}, "err_match": []any{"failed"}},
					"ip":     obj{"help": "Addresses", "os_cmd": obj{"linux": []any{"net_ip"}}, "sensitive": true, "timeout_sec": 0},
					"ipaddr": obj{"help": "Old name", "os_cmd": obj{"linux": []any{"net_ip"}}, "deprecated": "ip"},
				}},
		},
	})
}

func managedAlias() obj {
	return with(header("alias", "1.1.0"), obj{"alias_cmds": obj{
		"Quick": obj{"help": "Short names", "commands": obj{
			"up":    obj{"help": "uptime", "run": []any{"uptime"}, "usage": "fh up web1"},
			"check": obj{"help": "disk then ip", "run": []any{"disk", "ip"}},
			"old":   obj{"help": "old alias", "run": []any{"df"}, "deprecated": "up", "hidden": true},
		}},
	}})
}

// The custom test DB.
func customOS() obj {
	return with(header("linux", "0.1.0"), obj{"disclaimer": []any{"mine"}, "linux_cmds": obj{
		"my_load": obj{"cmd": "cat /proc/loadavg", "header": "Load"},
		"my_tool": obj{"cmd": "/usr/local/libexec/fetchhost/check-disk --quick", "header": "Check"},
	}})
}

func customCommands() obj {
	return with(header("fetchhost", "0.1.0"), obj{"disclaimer": []any{"mine"}, "fetchhost_cmds": obj{
		"Tools": obj{"help": "My tools", "commands": obj{
			"load":    obj{"help": "Load", "os_cmd": obj{"linux": []any{"my_load"}}},
			"mycheck": obj{"help": "Check", "os_cmd": obj{"linux": []any{"my_tool"}}},
		}},
	}})
}

func js(t *testing.T, v any) []byte {
	t.Helper()
	data, err := pkgman.JSON_MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// dbSet is one DB on disk: the file contents by name; nil leaves a file out.
type dbSet struct {
	commands, alias, os  []byte
	customCmds, customOS []byte
	dbDir, customDir     string
}

func newSet(t *testing.T) *dbSet {
	t.Helper()
	return &dbSet{
		commands: js(t, managedCommands()), alias: js(t, managedAlias()), os: js(t, managedOS()),
		dbDir: t.TempDir(), customDir: t.TempDir(),
	}
}

func (s *dbSet) withCustom(t *testing.T) *dbSet {
	t.Helper()
	s.customCmds, s.customOS = js(t, customCommands()), js(t, customOS())
	return s
}

func (s *dbSet) write(t *testing.T) {
	t.Helper()
	for dir, files := range map[string]map[string][]byte{
		s.dbDir:     {testFiles.Commands: s.commands, testFiles.Alias: s.alias, testFiles.OSLinux: s.os},
		s.customDir: {testFiles.CustomCommands: s.customCmds, testFiles.CustomOSLinux: s.customOS},
	} {
		for name, data := range files {
			path := pkgman.Path_filepath_Join(dir, name)
			pkgman.OS_Remove(path)
			if data == nil {
				continue
			}
			if err := pkgman.OS_WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func (s *dbSet) options(custom bool) Options {
	return Options{DBDir: s.dbDir, CustomDir: s.customDir, Files: testFiles, Platform: "linux",
		AppVersion: "0.1.0", Schema: testSchema, Internal: internalNames, LoadCustom: custom}
}

// load writes the files and loads them.
func (s *dbSet) load(t *testing.T, custom bool) (*DB, *models.AppError) {
	t.Helper()
	s.write(t)
	return Load(s.options(custom))
}

func (s *dbSet) mustLoad(t *testing.T, custom bool) *DB {
	t.Helper()
	db, err := s.load(t, custom)
	if err != nil {
		t.Fatalf("load: %v %v (%v)", err, err.Args, err.Cause)
	}
	return db
}

func wantID(t *testing.T, err *models.AppError, id string) {
	t.Helper()
	if err == nil || err.ID != id {
		t.Fatalf("want error %s, got %v %v", id, err, argsOf(err))
	}
}

func argsOf(err *models.AppError) map[string]string {
	if err == nil {
		return nil
	}
	return err.Args
}

// wantField checks a dbman.invalid_field error's file and field.
func wantField(t *testing.T, err *models.AppError, file, field string) {
	t.Helper()
	wantID(t, err, "dbman.invalid_field")
	if err.Args["file"] != file || err.Args["field"] != field {
		t.Fatalf("want %s %s, got %v (%v)", file, field, err.Args, err.Cause)
	}
}

// at walks into nested objects by keys.
func at(o obj, keys ...string) obj {
	for _, k := range keys {
		o = o[k].(obj)
	}
	return o
}

// warnings shows the load warnings as name|file|reason lines.
func warnings(db *DB) []string {
	var out []string
	for _, w := range db.Warnings {
		out = append(out, w.Args["name"]+"|"+w.Args["file"]+"|"+w.Args["reason"])
	}
	return out
}
