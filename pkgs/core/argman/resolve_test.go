package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/models"
)

func parse(t *testing.T, action string) models.ParsedAction {
	t.Helper()
	a, err := ParseAction(action)
	if err != nil {
		t.Fatalf("ParseAction(%q): %v", action, err)
	}
	return a
}

func TestLookup(t *testing.T) {
	db := testDB(t)
	cases := map[string]dbman.Kind{
		"help": dbman.Internal, "toml": dbman.Internal, "up": dbman.AliasKind, "uptime": dbman.CommandKind,
		"disk": dbman.CommandKind, "Disk": dbman.SectionKind, "DISK": dbman.SectionKind, "SYSTEM": dbman.SectionKind,
		"System": dbman.SectionKind, "UP": dbman.NotFound, "Quick": dbman.SectionKind, "nope": dbman.NotFound, "": dbman.NotFound,
	}
	for name, kind := range cases {
		if got := Lookup(db, name); got.Kind != kind {
			t.Errorf("Lookup(%q) = %v, want %v", name, got.Kind, kind)
		}
	}
	if e := Lookup(db, "DISK"); e.Name != "Disk" {
		t.Errorf("title case found %q", e.Name)
	}
}

func TestResolve(t *testing.T) {
	db := testDB(t)
	got, err := Resolve(db, parse(t, "json-up,df,disk,check"))
	if err != nil || len(got) != 4 {
		t.Fatalf("%v %v", got, err)
	}
	kinds := []dbman.Kind{dbman.AliasKind, dbman.CommandKind, dbman.CommandKind, dbman.AliasKind}
	for i, r := range got {
		if r.Entry.Kind != kinds[i] {
			t.Errorf("item %d: %v", i, r.Entry.Kind)
		}
	}
	if got[0].Type != models.ResponseJSON || got[0].Name != "up" || got[1].Type != models.ResponseNormal {
		t.Errorf("items %+v", got)
	}

	for action, item := range map[string]string{
		"df,help": "help", "help,df": "help", "Disk": "Disk", "DISK": "DISK", "System,df": "System", "Quick": "Quick", "json=help": "help",
		"json-version": "version", "df,update": "update", "raw": "raw",
	} {
		_, err := Resolve(db, parse(t, action))
		wantID(t, err, "argman.cannot_use_internal")
		if err.Args["item"] != item {
			t.Errorf("%q names %q", action, err.Args["item"])
		}
	}
	for action, item := range map[string]string{"nope": "nope", "df,nope,up": "nope", "UP": "UP", "a=json,df": "a=json", "df,System": "system"} {
		_, err := Resolve(db, parse(t, action))
		wantID(t, err, "argman.cmd_not_exist")
		if err.Args["item"] != item {
			t.Errorf("%q names %q", action, err.Args["item"])
		}
	}
}

func TestSingleInternal(t *testing.T) {
	for action, want := range map[string]string{
		"help": "help", "HELP": "", "version-switch": "version-switch", "json-help": "", "json=help": "",
		"help=raw": "", "help,version": "", "uptime": "", "json": "json", "toml": "",
	} {
		c, ok := SingleInternal(parse(t, action))
		if ok != (want != "") || c.Name != want {
			t.Errorf("SingleInternal(%q) = %q %v", action, c.Name, ok)
		}
	}
}

func TestInternalNameClash(t *testing.T) {
	// A DB command or alias may not use an internal name, so such a DB does
	// not load at all. Format names have their own rule.
	clashes := map[string][2]string{
		"command help":      {pkgman.Strings_Replace(testCommands, `"df":`, `"help":`, 1), ""},
		"command db-switch": {pkgman.Strings_Replace(testCommands, `"solo":`, `"db-switch":`, 1), ""},
		"alias update":      {"", pkgman.Strings_Replace(testAlias, `"up":`, `"update":`, 1)},
		"parent init":       {pkgman.Strings_Replace(testCommands, `"name": "disk"`, `"name": "init"`, 1), ""},
	}
	for name, files := range clashes {
		_, err := loadDB(t, files[0], files[1], "")
		if err == nil || err.ID != "dbman.name_collision" || !pkgman.Strings_Contains(err.Args["where"], "internal command") {
			t.Errorf("%s: %v %v", name, err, errArgs(err))
		}
	}
	formats := map[string][2]string{
		"alias toml":  {"", pkgman.Strings_Replace(testAlias, `"up":`, `"toml":`, 1)},
		"parent json": {pkgman.Strings_Replace(testCommands, `"name": "disk"`, `"name": "json"`, 1), ""},
		"command raw": {pkgman.Strings_Replace(testCommands, `"solo":`, `"raw":`, 1), ""},
	}
	for name, files := range formats {
		_, err := loadDB(t, files[0], files[1], "")
		if err == nil || err.ID != "dbman.invalid_field" {
			t.Errorf("%s: %v %v", name, err, errArgs(err))
		}
	}
}
