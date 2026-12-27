package dbman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

// custom edits the custom files, loads with custom on and returns the result.
func custom(t *testing.T, edit func(c, o obj)) *DBErr {
	t.Helper()
	s := newSet(t)
	c, o := customCommands(), customOS()
	edit(c, o)
	s.customCmds, s.customOS = js(t, c), js(t, o)
	db, err := s.load(t, true)
	return &DBErr{db, err}
}

func customCmd(c obj) obj { return at(c, "fetchhost_cmds", "Tools", "commands") }

// wantSkipped checks the DB loaded with exactly these warnings.
func wantSkipped(t *testing.T, r *DBErr, want ...string) {
	t.Helper()
	if r.err != nil {
		t.Fatalf("load: %v %v (%v)", r.err, r.err.Args, r.err.Cause)
	}
	got := warnings(r.db)
	if pkgman.Strings_Join(got, "\n") != pkgman.Strings_Join(want, "\n") {
		t.Errorf("warnings:\n%s\nwant:\n%s", pkgman.Strings_Join(got, "\n"), pkgman.Strings_Join(want, "\n"))
	}
	for _, w := range r.db.Warnings {
		if w.ID != "dbman.custom_skipped" {
			t.Errorf("warning id %s", w.ID)
		}
	}
}

func TestCustomLoads(t *testing.T) {
	r := custom(t, func(c, o obj) {})
	wantSkipped(t, r)
	db := r.db
	sec := db.Resolve("Custom_Tools")
	if sec.Kind != SectionKind || !sec.Section.Custom || pkgman.Strings_Join(sec.Section.Commands, ",") != "load,mycheck" {
		t.Fatalf("section %+v", sec)
	}
	if db.Resolve("Tools").Kind != NotFound {
		t.Error("the name without the prefix resolves")
	}
	c := db.Resolve("load").Command
	if !c.Custom || c.Section != "Custom_Tools" || pkgman.Strings_Join(c.OSIDs, ",") != "my_load" {
		t.Errorf("load %+v", c)
	}
	// Custom commands get the managed error matches but not its sudo or
	// timeout defaults.
	if pkgman.Strings_Join(c.ErrMatch, "|") != "not found" || c.TimeoutSec != 0 || c.Elevate {
		t.Errorf("inherited %+v", c)
	}
	if o, ok := db.OSCommand("my_tool"); !ok || !o.Custom {
		t.Errorf("my_tool %+v", o)
	}
	if o, _ := db.OSCommand("disk_df"); o.Custom {
		t.Error("managed OS command marked custom")
	}
	if v := db.Versions(); v.CustomCommands != "0.1.0" || v.CustomOS != "0.1.0" || v.Commands != "1.2.0" {
		t.Errorf("versions %+v", v)
	}
	// A custom command may use a managed OS command.
	r = custom(t, func(c, o obj) { customCmd(c)["df2"] = obj{"help": "x", "os_cmd": obj{"linux": []any{"disk_df"}}} })
	wantSkipped(t, r)
	// Custom defaults replace or add to the managed error matches.
	r = custom(t, func(c, o obj) {
		c["defaults"] = obj{"err_match_add": []any{"exit 1"}, "elevate": true, "timeout_sec": 7}
	})
	if c := r.db.Resolve("load").Command; pkgman.Strings_Join(c.ErrMatch, "|") != "not found|exit 1" || !c.Elevate || c.TimeoutSec != 7 {
		t.Errorf("custom defaults %+v", c)
	}
	r = custom(t, func(c, o obj) { customCmd(c)["load"].(obj)["err_match"] = []any{"bad"} })
	if c := r.db.Resolve("load").Command; pkgman.Strings_Join(c.ErrMatch, "|") != "bad" {
		t.Errorf("replace %v", c.ErrMatch)
	}
	// The managed DB's matches do not pick up custom ones.
	if c := r.db.Resolve("df").Command; pkgman.Strings_Join(c.ErrMatch, "|") != "not found|no such file" {
		t.Errorf("managed changed %v", c.ErrMatch)
	}
	// A custom parent.
	r = custom(t, func(c, o obj) { at(c, "fetchhost_cmds", "Tools")["parent"] = obj{"name": "tools", "help": "All"} })
	wantSkipped(t, r)
	if p := r.db.Resolve("tools").Command; !p.IsParent || !p.Custom || pkgman.Strings_Join(p.Children, ",") != "load,mycheck" {
		t.Errorf("parent %+v", p)
	}
}

func TestCustomPrefix(t *testing.T) {
	// The prefix may be written or not; a plain name wins over a prefixed one.
	r := custom(t, func(c, o obj) {
		secs := at(c, "fetchhost_cmds")
		secs["Custom_Tools"] = obj{"help": "x", "commands": obj{"other": obj{"help": "x", "os_cmd": obj{"linux": []any{"my_load"}}}}}
		secs["Custom_More"] = obj{"help": "x", "commands": obj{"more": obj{"help": "x", "os_cmd": obj{"linux": []any{"my_load"}}}}}
	})
	wantSkipped(t, r, `Custom_Tools|custom_fetchhost.fhdb|the name "Custom_Tools" is already used (two sections in custom_fetchhost.fhdb)`)
	if r.db.Resolve("Custom_More").Kind != SectionKind || r.db.Resolve("other").Kind != NotFound || r.db.Resolve("load").Kind != CommandKind {
		t.Error("prefix order")
	}
	if got := sectionOrder(map[string]*sectionDef{"Custom_A": nil, "B": nil, "A": nil, "Custom_C": nil}, true); pkgman.Strings_Join(got, ",") != "A,B,Custom_A,Custom_C" {
		t.Errorf("order %v", got)
	}
	if got := sectionOrder(map[string]*sectionDef{"Custom_A": nil, "B": nil}, false); pkgman.Strings_Join(got, ",") != "B,Custom_A" {
		t.Errorf("managed order %v", got)
	}
	// The name rule applies after the prefix.
	r = custom(t, func(c, o obj) {
		at(c, "fetchhost_cmds")["Custom_tools"] = obj{"help": "x", "commands": obj{"t2": obj{"help": "x", "os_cmd": obj{"linux": []any{"my_load"}}}}}
	})
	wantSkipped(t, r, "Custom_tools|custom_fetchhost.fhdb|fetchhost_cmds.Custom_tools: a section name must start with an uppercase letter, then letters, digits or -")
	// A custom section may use a managed section's name, because it is shown
	// with the prefix.
	r = custom(t, func(c, o obj) {
		at(c, "fetchhost_cmds")["Disk"] = obj{"help": "x", "commands": obj{"d2": obj{"help": "x", "os_cmd": obj{"linux": []any{"my_load"}}}}}
	})
	wantSkipped(t, r)
	if r.db.Resolve("Custom_Disk").Kind != SectionKind || r.db.Resolve("Disk").Section.Custom {
		t.Error("Custom_Disk")
	}
}

func TestCustomClashes(t *testing.T) {
	file := testFiles.CustomCommands
	ok := obj{"help": "x", "os_cmd": obj{"linux": []any{"my_load"}}}
	cases := map[string]string{
		"df":     `the name "df" is already used (command in fetchhost.fhdb and command in custom_fetchhost.fhdb)`,
		"disk":   `the name "disk" is already used (parent in fetchhost.fhdb and command in custom_fetchhost.fhdb)`,
		"up":     `the name "up" is already used (alias in alias.fhdb and command in custom_fetchhost.fhdb)`,
		"help":   `the name "help" is already used (internal command and command in custom_fetchhost.fhdb)`,
		"update": `the name "update" is already used (internal command and command in custom_fetchhost.fhdb)`,
	}
	for name, reason := range cases {
		r := custom(t, func(c, o obj) { customCmd(c)[name] = ok })
		wantSkipped(t, r, name+"|"+file+"|"+reason)
		// The managed entry is kept.
		if k := r.db.Resolve(name).Kind; k == CommandKind && r.db.Resolve(name).Command.Custom {
			t.Errorf("%s was replaced", name)
		}
	}
	// A custom parent that clashes skips the whole section.
	r := custom(t, func(c, o obj) { at(c, "fetchhost_cmds", "Tools")["parent"] = obj{"name": "ip", "help": "x"} })
	wantSkipped(t, r, `Tools|custom_fetchhost.fhdb|the name "ip" is already used (command in fetchhost.fhdb and parent in custom_fetchhost.fhdb)`)
	if r.db.Resolve("load").Kind != NotFound || r.db.Resolve("Custom_Tools").Kind != NotFound {
		t.Error("section stayed")
	}
	// A custom OS id that clashes is skipped; the managed text is kept.
	r = custom(t, func(c, o obj) { osCmds(o)["disk_df"] = obj{"cmd": "df -i", "header": "x"} })
	wantSkipped(t, r, "disk_df|custom_os_linux.fhdb|the name \"disk_df\" is already used (OS command in the managed DB and in custom_os_linux.fhdb)")
	if o, _ := r.db.OSCommand("disk_df"); o.Cmd != "df -h" || o.Custom {
		t.Errorf("disk_df %+v", o)
	}
	// Names claimed by a skipped section are free again.
	r = custom(t, func(c, o obj) {
		secs := at(c, "fetchhost_cmds")
		secs["Aa"] = obj{"help": "x", "parent": obj{"name": "aa", "help": "x"}, "commands": obj{
			"shared": obj{"help": "x", "os_cmd": obj{"linux": []any{"my_load"}}},
			"bad":    obj{"help": "x", "os_cmd": obj{"linux": []any{"nope"}}, "in_parent": true},
		}}
		at(secs, "Aa", "commands", "shared")["in_parent"] = false
		secs["Bb"] = obj{"help": "x", "parent": obj{"name": "aa", "help": "x"}, "commands": obj{"shared": ok}}
	})
	wantSkipped(t, r,
		`bad|custom_fetchhost.fhdb|fetchhost_cmds.Aa.commands.bad.os_cmd.linux[0]: unknown OS command id "nope"`,
		"Aa|custom_fetchhost.fhdb|fetchhost_cmds.Aa.parent: every command has in_parent false, so the parent has nothing to run")
	if p := r.db.Resolve("aa").Command; p == nil || p.Section != "Custom_Bb" || r.db.Resolve("shared").Command.Section != "Custom_Bb" {
		t.Errorf("names not freed: %+v", r.db.Resolve("aa"))
	}
}

func TestCustomBadEntries(t *testing.T) {
	file := testFiles.CustomCommands
	cases := map[string]struct {
		edit func(c, o obj)
		want []string
	}{
		"no help": {func(c, o obj) { delete(customCmd(c)["load"].(obj), "help") },
			[]string{"load|" + file + "|fetchhost_cmds.Tools.commands.load.help: help is required"}},
		"bad name": {func(c, o obj) { customCmd(c)["My"] = obj{"help": "x", "os_cmd": obj{"linux": []any{"my_load"}}} },
			[]string{"My|" + file + "|fetchhost_cmds.Tools.commands.My: a name must be lowercase letters, digits and -, starting with a letter"}},
		"format name": {func(c, o obj) { customCmd(c)["json-load"] = obj{"help": "x", "os_cmd": obj{"linux": []any{"my_load"}}} },
			[]string{"json-load|" + file + `|fetchhost_cmds.Tools.commands.json-load: a name may not be or start with the response type "json"`}},
		"unknown os id": {func(c, o obj) { customCmd(c)["load"].(obj)["os_cmd"] = obj{"linux": []any{"nope"}} },
			[]string{"load|" + file + `|fetchhost_cmds.Tools.commands.load.os_cmd.linux[0]: unknown OS command id "nope"`}},
		"empty section": {func(c, o obj) {
			at(c, "fetchhost_cmds")["Empty"] = obj{"help": "x", "commands": obj{"e1": obj{"help": "x"}}}
		}, []string{
			"e1|" + file + "|fetchhost_cmds.Empty.commands.e1.os_cmd: os_cmd needs at least one platform",
			"Empty|" + file + "|fetchhost_cmds.Empty.commands: no usable commands are left in this section"}},
		"bad deprecated": {func(c, o obj) { customCmd(c)["load"].(obj)["deprecated"] = "nope" },
			[]string{"load|" + file + `|fetchhost_cmds.Tools.commands.load.deprecated: "nope" is not a command or alias`}},
		"bad os entry": {func(c, o obj) { osCmds(o)["my_bad"] = obj{"cmd": "ls"} },
			[]string{"my_bad|custom_os_linux.fhdb|linux_cmds.my_bad.header: header is required"}},
		"bad os id": {func(c, o obj) { osCmds(o)["My-bad"] = obj{"cmd": "ls", "header": "x"} },
			[]string{"My-bad|custom_os_linux.fhdb|linux_cmds.My-bad: an OS command id must be lowercase letters, digits and _, starting with a letter"}},
		"section defaults": {func(c, o obj) { at(c, "fetchhost_cmds", "Tools")["defaults"] = obj{"timeout_sec": -1} },
			[]string{"Tools|" + file + "|fetchhost_cmds.Tools.defaults.timeout_sec: must be 0 or more"}},
	}
	for name, c := range cases {
		r := custom(t, c.edit)
		t.Run(name, func(t *testing.T) { wantSkipped(t, r, c.want...) })
	}
	// A deprecated custom command may point at a managed one, or at another
	// custom one.
	r := custom(t, func(c, o obj) {
		customCmd(c)["load"].(obj)["deprecated"] = "uptime"
		customCmd(c)["mycheck"].(obj)["deprecated"] = "load"
	})
	wantSkipped(t, r)
	// A skipped deprecated command leaves its parent and section. The parent
	// name sorts before its commands here; see the report for the other order.
	r = custom(t, func(c, o obj) {
		at(c, "fetchhost_cmds", "Tools")["parent"] = obj{"name": "a-tools", "help": "x"}
		for _, v := range customCmd(c) {
			v.(obj)["deprecated"] = "nope"
		}
	})
	if r.err != nil || len(r.db.Warnings) != 2 || r.db.Resolve("a-tools").Kind != NotFound || r.db.Resolve("Custom_Tools").Kind != NotFound {
		t.Errorf("all deprecated: %v %v", r.err, warnings(r.db))
	}
}

func TestCustomDeprecatedParentSortsLast(t *testing.T) {
	// The parent's name sorts after its commands, and every command is
	// skipped; the load must not panic.
	var r *DBErr
	func() {
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("Load panicked: %v", p)
			}
		}()
		r = custom(t, func(c, o obj) {
			at(c, "fetchhost_cmds", "Tools")["parent"] = obj{"name": "tools", "help": "x"}
			for _, v := range customCmd(c) {
				v.(obj)["deprecated"] = "nope"
			}
		})
	}()
	file := testFiles.CustomCommands
	wantSkipped(t, r,
		"load|"+file+`|fetchhost_cmds.Tools.commands.load.deprecated: "nope" is not a command or alias`,
		"mycheck|"+file+`|fetchhost_cmds.Tools.commands.mycheck.deprecated: "nope" is not a command or alias`)
	if r.db.Resolve("tools").Kind != NotFound || r.db.Resolve("Custom_Tools").Kind != NotFound {
		t.Error("the parent or section stayed")
	}
}

func TestCustomOSNoCmd(t *testing.T) {
	// A custom OS entry with no cmd is skipped like any bad entry; it does
	// not reject the load.
	for name, def := range map[string]any{"no cmd": obj{"header": "x"}, "null entry": nil} {
		r := custom(t, func(c, o obj) { osCmds(o)["my_empty"] = def })
		t.Run(name, func(t *testing.T) {
			wantSkipped(t, r, "my_empty|custom_os_linux.fhdb|linux_cmds.my_empty.cmd: cmd is required")
		})
	}
}

func TestCustomWholeFile(t *testing.T) {
	whole := "(whole file)"
	for name, c := range map[string]struct {
		edit func(c, o obj)
		want []string
	}{
		"newer schema": {func(c, o obj) { c["db_schema"] = 4 },
			// The version named is the file's min_app_version.
			[]string{whole + "|custom_fetchhost.fhdb|it needs fetchhost 0.1.0 or newer"}},
		"older schema": {func(c, o obj) { o["db_schema"] = 1 },
			// Without the OS file its commands are skipped too.
			[]string{whole + "|custom_os_linux.fhdb|its db_schema is too old",
				"load|custom_fetchhost.fhdb|fetchhost_cmds.Tools.commands.load.os_cmd.linux[0]: unknown OS command id \"my_load\"",
				"mycheck|custom_fetchhost.fhdb|fetchhost_cmds.Tools.commands.mycheck.os_cmd.linux[0]: unknown OS command id \"my_tool\"",
				"Tools|custom_fetchhost.fhdb|fetchhost_cmds.Tools.commands: no usable commands are left in this section"}},
		"newer app": {func(c, o obj) { c["min_app_version"] = "0.9.0" },
			[]string{whole + "|custom_fetchhost.fhdb|it needs fetchhost 0.9.0 or newer"}},
		"no header": {func(c, o obj) { delete(c, "db_schema") },
			[]string{whole + "|custom_fetchhost.fhdb|header: missing db_schema"}},
		"unknown key": {func(c, o obj) { c["extra"] = 1 },
			[]string{whole + "|custom_fetchhost.fhdb|extra: unknown key"}},
		"bad os shape": {func(c, o obj) { o["linux_cmds"] = []any{} },
			[]string{whole + "|custom_os_linux.fhdb|linux_cmds: has the wrong type",
				"load|custom_fetchhost.fhdb|fetchhost_cmds.Tools.commands.load.os_cmd.linux[0]: unknown OS command id \"my_load\"",
				"mycheck|custom_fetchhost.fhdb|fetchhost_cmds.Tools.commands.mycheck.os_cmd.linux[0]: unknown OS command id \"my_tool\"",
				"Tools|custom_fetchhost.fhdb|fetchhost_cmds.Tools.commands: no usable commands are left in this section"}},
		"bad defaults": {func(c, o obj) { c["defaults"] = obj{"timeout_sec": -1} },
			[]string{whole + "|custom_fetchhost.fhdb|defaults.timeout_sec: must be 0 or more"}},
	} {
		r := custom(t, c.edit)
		t.Run(name, func(t *testing.T) { wantSkipped(t, r, c.want...) })
	}
	// A schema the app reads but that differs from the managed file loads.
	r := custom(t, func(c, o obj) { c["db_schema"], o["db_schema"] = 3, 3 })
	wantSkipped(t, r)
	if r.db.Resolve("load").Kind != CommandKind {
		t.Error("schema 3 custom file not loaded")
	}
	// A repeated key or broken JSON skips the file.
	s := newSet(t).withCustom(t)
	s.customCmds = []byte(`{"fetchhost_db_version": "0.1.0", "db_schema": 2, "min_app_version": "0.1.0", "fetchhost_cmds": {}, "fetchhost_cmds": {}}`)
	s.customOS = []byte(`{`)
	db := s.mustLoad(t, true)
	got := warnings(db)
	if len(got) != 2 || got[0] != whole+"|custom_os_linux.fhdb|header: "+argsCause(db, 0) ||
		got[1] != whole+"|custom_fetchhost.fhdb|fetchhost_cmds: this key appears more than once" {
		t.Errorf("%q", got)
	}
	// Without the OS file the commands that use it are skipped.
	if db.Resolve("load").Kind != NotFound {
		t.Error("load stayed")
	}
}

func argsCause(db *DB, i int) string {
	w := db.Warnings[i]
	return pkgman.Strings_TrimPrefix(w.Args["reason"], "header: ")
}

func TestCustomDanger(t *testing.T) {
	// A custom OS command that fails the danger check rejects the whole load.
	r := custom(t, func(c, o obj) { osCmds(o)["my_wipe"] = obj{"cmd": "rm -rf /tmp/x", "header": "x"} })
	if r.err == nil || r.err.ID != "dbman.danger_command" || r.err.Args["file"] != testFiles.CustomOSLinux || r.err.Args["name"] != "my_wipe" {
		t.Fatalf("%v %v", r.err, argsOf(r.err))
	}
	// Even an entry that would be skipped for another reason.
	r = custom(t, func(c, o obj) { osCmds(o)["Bad-ID"] = obj{"cmd": "ls > out.txt", "header": "x"} })
	wantID(t, r.err, "dbman.danger_command")
	// A program in the custom script folder passes; elsewhere it does not.
	r = custom(t, func(c, o obj) { osCmds(o)["my_tool"] = obj{"cmd": "/opt/tools/check", "header": "x"} })
	wantID(t, r.err, "dbman.danger_command")
	// A custom parent note is quoted like a managed one.
	r = custom(t, func(c, o obj) { customCmd(c)["load"].(obj)["parent_note"] = "it's $(fine)" })
	wantSkipped(t, r)
}
