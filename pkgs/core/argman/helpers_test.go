package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/models"
)

func ctx() pkgman.Context_Context { return pkgman.Context_Background() }

func wantID(t *testing.T, err *models.AppError, id string) {
	t.Helper()
	if err == nil || err.ID != id {
		t.Fatalf("want error %s, got %v", id, err)
	}
}

// scriptAsk answers from a script in order and records every question. The
// end of the script fails the question, as Ctrl-C would.
type scriptAsk struct {
	script []string
	asked  []string
	err    error // returned instead of an answer when set
}

var errStopped = pkgman.Errors_New("stopped")

func (s *scriptAsk) next(p string) (string, error) {
	s.asked = append(s.asked, p)
	if s.err != nil {
		return "", s.err
	}
	if len(s.script) == 0 {
		return "", errStopped
	}
	a := s.script[0]
	s.script = s.script[1:]
	return a, nil
}

func (s *scriptAsk) AskLine(_ pkgman.Context_Context, p string) (string, error) { return s.next(p) }

func (s *scriptAsk) AskYesNo(_ pkgman.Context_Context, p string) (bool, error) {
	a, err := s.next(p)
	return a == "y", err
}

func (s *scriptAsk) AskSecret(_ pkgman.Context_Context, p string) (models.Secret, error) {
	a, err := s.next(p)
	return models.NewSecret([]byte(a)), err
}

var testFiles = models.ConfFiles{
	Commands: "fetchhost.fhdb", Alias: "alias.fhdb", OSLinux: "os_linux.fhdb",
	CustomCommands: "custom_fetchhost.fhdb", CustomOSLinux: "custom_os_linux.fhdb",
}

const dbHead = `"db_schema": 1, "min_app_version": "0.1.0"`

// The test DB: a section with a parent, a section without one, OS commands
// with their own sudo and timeout, and aliases that name a command and a
// parent.
const testOS = `{"linux_db_version": "0.1.0", ` + dbHead + `, "linux_cmds": {
	"disk_df":   {"cmd": "df -h", "header": "Disk usage"},
	"disk_du":   {"cmd": "du -sh /var", "header": "Var size", "elevate": true, "timeout_sec": 30},
	"up_uptime": {"cmd": "uptime", "header": "Uptime"},
	"up_who":    {"cmd": "who", "header": "Users", "elevate": false},
	"net_ip":    {"cmd": "ip addr", "header": "Addresses"}
}}`

const testCommands = `{"fetchhost_db_version": "0.4.0", ` + dbHead + `,
"defaults": {"elevate": false, "err_match": ["not found"], "timeout_sec": 10},
"fetchhost_cmds": {
	"Disk": {"help": "Disk checks", "parent": {"name": "disk", "help": "Run every disk check"},
		"defaults": {"err_match_add": ["no such file"]},
		"commands": {
			"df":       {"help": "Disk usage", "os_cmd": {"linux": ["disk_df"]}},
			"du":       {"help": "Var size", "os_cmd": {"linux": ["disk_du"]}, "timeout_sec": 20},
			"inodes":   {"help": "Inodes", "os_cmd": {"linux": ["disk_df"]}, "parent_note": "Run df -i on its own"},
			"winonly":  {"help": "Not on linux", "os_cmd": {"windows": ["win_disk"]}},
			"solo":     {"help": "Not in the parent", "os_cmd": {"linux": ["disk_df"]}, "in_parent": false}
		}},
	"System": {"help": "System checks",
		"commands": {
			"uptime": {"help": "Uptime and users", "os_cmd": {"linux": ["up_uptime", "up_who"]}, "elevate": true},
			"ip":     {"help": "Addresses", "os_cmd": {"linux": ["net_ip"]}, "sensitive": true}
		}}
}}`

const testAlias = `{"alias_db_version": "0.1.0", ` + dbHead + `, "alias_cmds": {
	"Quick": {"help": "Short names", "commands": {
		"up":    {"help": "uptime", "run": ["uptime"]},
		"check": {"help": "disk then ip", "run": ["disk", "ip"]},
		"note":  {"help": "inodes on its own", "run": ["inodes", "winonly"]}
	}}
}}`

// loadDB writes the DB files to a temp folder and loads them as the app
// does. Empty arguments use the test DB.
func loadDB(t *testing.T, commands, alias, os string) (*dbman.DB, *models.AppError) {
	t.Helper()
	if commands == "" {
		commands = testCommands
	}
	if alias == "" {
		alias = testAlias
	}
	if os == "" {
		os = testOS
	}
	dir := t.TempDir()
	for name, data := range map[string]string{testFiles.Commands: commands, testFiles.Alias: alias, testFiles.OSLinux: os} {
		if err := pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dbman.Load(dbman.Options{
		DBDir: dir, CustomDir: t.TempDir(), Files: testFiles, Platform: "linux",
		AppVersion: "0.1.0", Schema: models.SchemaRange{Min: 1, Max: 1}, Internal: ReservedNames(),
	})
}

func testDB(t *testing.T) *dbman.DB {
	t.Helper()
	db, err := loadDB(t, "", "", "")
	if err != nil {
		t.Fatalf("load: %v %v", err, err.Args)
	}
	return db
}
