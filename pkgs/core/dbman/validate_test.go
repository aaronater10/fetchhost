package dbman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// change edits the managed files, loads them and returns the error.
func change(t *testing.T, edit func(c, a, os obj)) *DBErr {
	t.Helper()
	s := newSet(t)
	c, a, o := managedCommands(), managedAlias(), managedOS()
	edit(c, a, o)
	s.commands, s.alias, s.os = js(t, c), js(t, a), js(t, o)
	db, err := s.load(t, false)
	return &DBErr{db, err}
}

// DBErr is what a changed DB gave.
type DBErr struct {
	db  *DB
	err *models.AppError
}

func osCmds(o obj) obj            { return at(o, "linux_cmds") }
func section(c obj, n string) obj { return at(c, "fetchhost_cmds", n) }
func cmds(c obj, sec string) obj  { return at(c, "fetchhost_cmds", sec, "commands") }
func aliases(a obj) obj           { return at(a, "alias_cmds", "Quick", "commands") }

func TestOSCommands(t *testing.T) {
	db := newSet(t).mustLoad(t, false)
	o, ok := db.OSCommand("disk_du")
	if !ok || o.Cmd != "du -sh /var" || o.Header != "Var size" || o.Elevate == nil || !*o.Elevate || o.TimeoutSec != 30 || o.Custom {
		t.Errorf("disk_du %+v", o)
	}
	if o, _ := db.OSCommand("up_who"); o.Elevate == nil || *o.Elevate {
		t.Errorf("up_who %+v", o)
	}
	if o, _ := db.OSCommand("disk_df"); o.Elevate != nil || o.TimeoutSec != 0 {
		t.Errorf("disk_df %+v", o)
	}
	if _, ok := db.OSCommand("nope"); ok {
		t.Error("nope found")
	}

	cases := map[string]struct {
		edit  func(o obj)
		field string
	}{
		"capital id":       {func(o obj) { osCmds(o)["Disk_x"] = obj{"cmd": "ls", "header": "x"} }, "linux_cmds.Disk_x"},
		"dash id":          {func(o obj) { osCmds(o)["disk-x"] = obj{"cmd": "ls", "header": "x"} }, "linux_cmds.disk-x"},
		"digit first":      {func(o obj) { osCmds(o)["1disk"] = obj{"cmd": "ls", "header": "x"} }, "linux_cmds.1disk"},
		"no header":        {func(o obj) { osCmds(o)["a"] = obj{"cmd": "ls"} }, "linux_cmds.a.header"},
		"negative timeout": {func(o obj) { osCmds(o)["a"] = obj{"cmd": "ls", "header": "x", "timeout_sec": -1} }, "linux_cmds.a.timeout_sec"},
		"unknown key":      {func(o obj) { osCmds(o)["a"] = obj{"cmd": "ls", "header": "x", "shell": "bash"} }, "linux_cmds.a.shell"},
		"wrong type":       {func(o obj) { osCmds(o)["a"] = obj{"cmd": "ls", "header": "x", "elevate": "yes"} }, "linux_cmds.a.elevate"},
	}
	for name, c := range cases {
		r := change(t, func(_, _, o obj) { c.edit(o) })
		if r.err == nil {
			t.Errorf("%s loaded", name)
			continue
		}
		wantField(t, appErr(r), testFiles.OSLinux, c.field)
	}
	// A zero timeout is allowed.
	if r := change(t, func(_, _, o obj) { osCmds(o)["a"] = obj{"cmd": "ls", "header": "x", "timeout_sec": 0} }); r.err != nil {
		t.Errorf("zero timeout: %v", r.err)
	}
}

func TestOSNoCmd(t *testing.T) {
	// A managed OS entry with no cmd is a field error, not a danger hit.
	for name, def := range map[string]any{"no cmd": obj{"header": "x"}, "null entry": nil} {
		r := change(t, func(_, _, o obj) { osCmds(o)["a"] = def })
		t.Run(name, func(t *testing.T) { wantField(t, appErr(r), testFiles.OSLinux, "linux_cmds.a.cmd") })
	}
}

func TestInheritance(t *testing.T) {
	db := newSet(t).mustLoad(t, false)
	type want struct {
		elevate bool
		timeout int
		match   string
	}
	for name, w := range map[string]want{
		"df":      {false, 10, "not found|no such file"}, // the command turns off the section's sudo
		"du":      {true, 20, "not found|no such file"},  // section sudo, own timeout
		"inodes":  {true, 10, "not found|no such file"},  // all from above
		"winonly": {true, 10, "not found|no such file"},
		"uptime":  {false, 10, "failed"}, // replaces the error matches
		"ip":      {false, 0, "not found"},
	} {
		c := db.Resolve(name).Command
		if c.Elevate != w.elevate || c.TimeoutSec != w.timeout || pkgman.Strings_Join(c.ErrMatch, "|") != w.match {
			t.Errorf("%s: sudo %v timeout %d match %v", name, c.Elevate, c.TimeoutSec, c.ErrMatch)
		}
	}
	// err_match_add on a command adds to what it inherits.
	r := change(t, func(c, _, _ obj) { cmds(c, "System")["ip"].(obj)["err_match_add"] = []any{"denied"} })
	if m := r.db.Resolve("ip").Command.ErrMatch; pkgman.Strings_Join(m, "|") != "not found|denied" {
		t.Errorf("add: %v", m)
	}
	// Negative timeouts at each level.
	for field, edit := range map[string]func(c obj){
		"defaults.timeout_sec":                        func(c obj) { at(c, "defaults")["timeout_sec"] = -1 },
		"fetchhost_cmds.Disk.defaults.timeout_sec":    func(c obj) { at(c, "fetchhost_cmds", "Disk", "defaults")["timeout_sec"] = -5 },
		"fetchhost_cmds.Disk.commands.df.timeout_sec": func(c obj) { cmds(c, "Disk")["df"].(obj)["timeout_sec"] = -1 },
	} {
		r := change(t, func(c, _, _ obj) { edit(c) })
		wantField(t, appErr(r), testFiles.Commands, field)
	}

	// apply on its own.
	base := inherited{elevate: true, errMatch: []string{"a"}, timeout: 5}
	if got, err := base.apply(nil, "p", "f"); err != nil || !got.elevate || got.timeout != 5 {
		t.Errorf("nil: %+v", got)
	}
	f, ten := false, 10
	got, _ := base.apply(&defaultsDef{Elevate: &f, TimeoutSec: &ten, ErrMatchAdd: []string{"b"}}, "p", "f")
	if got.elevate || got.timeout != 10 || pkgman.Strings_Join(got.errMatch, "|") != "a|b" {
		t.Errorf("override: %+v", got)
	}
	if pkgman.Strings_Join(base.errMatch, "|") != "a" {
		t.Error("the parent's list was changed")
	}
	empty := []string{}
	if got, _ := base.apply(&defaultsDef{ErrMatch: &empty}, "p", "f"); len(got.errMatch) != 0 {
		t.Errorf("empty replace: %v", got.errMatch)
	}
}

func appErr(r *DBErr) *models.AppError { return r.err }

func TestSections(t *testing.T) {
	db := newSet(t).mustLoad(t, false)
	disk := db.Resolve("Disk").Section
	if disk.Parent != "disk" || pkgman.Strings_Join(disk.Commands, ",") != "df,du,inodes,solo,winonly" || disk.Custom || disk.AliasGroup {
		t.Errorf("Disk %+v", disk)
	}
	p := db.Resolve("disk").Command
	if !p.IsParent || pkgman.Strings_Join(p.Children, ",") != "df,du,inodes,winonly" || !p.Elevate || !p.Available || p.Section != "Disk" {
		t.Errorf("parent %+v", p)
	}
	if sys := db.Resolve("System").Section; sys.Parent != "" || pkgman.Strings_Join(sys.Commands, ",") != "ip,ipaddr,uptime" {
		t.Errorf("System %+v", sys)
	}
	// A command for another platform only is loaded but not available.
	w := db.Resolve("winonly").Command
	if w.Available || len(w.OSIDs) != 0 {
		t.Errorf("winonly %+v", w)
	}
	if c := db.Resolve("uptime").Command; pkgman.Strings_Join(c.OSIDs, ",") != "up_uptime,up_who" || !c.Available {
		t.Errorf("uptime %+v", c)
	}
	if c := db.Resolve("solo").Command; c.InParent || !c.Hidden {
		t.Errorf("solo %+v", c)
	}

	cases := map[string]struct {
		edit  func(c obj)
		field string
	}{
		"lowercase name": {func(c obj) {
			at(c, "fetchhost_cmds")["tools"] = obj{"help": "x", "commands": obj{"t": obj{"help": "x", "os_cmd": obj{"linux": []any{"disk_df"}}}}}
		}, "fetchhost_cmds.tools"},
		"underscore":     {func(c obj) { at(c, "fetchhost_cmds")["My_Tools"] = obj{"help": "x"} }, "fetchhost_cmds.My_Tools"},
		"no commands":    {func(c obj) { at(c, "fetchhost_cmds")["Empty"] = obj{"help": "x", "commands": obj{}} }, "fetchhost_cmds.Empty.commands"},
		"null section":   {func(c obj) { at(c, "fetchhost_cmds")["Empty"] = nil }, "fetchhost_cmds.Empty.commands"},
		"bad parent":     {func(c obj) { section(c, "System")["parent"] = obj{"name": "Sys", "help": "x"} }, "fetchhost_cmds.System.parent.name"},
		"parent no help": {func(c obj) { section(c, "System")["parent"] = obj{"name": "sys"} }, "fetchhost_cmds.System.parent.help"},
		"parent format":  {func(c obj) { section(c, "System")["parent"] = obj{"name": "yaml-all", "help": "x"} }, "fetchhost_cmds.System.parent.name"},
		"nothing in parent": {func(c obj) {
			section(c, "System")["parent"] = obj{"name": "sys", "help": "x"}
			for _, v := range cmds(c, "System") {
				v.(obj)["in_parent"] = false
			}
		}, "fetchhost_cmds.System.parent"},
		"parent unknown key": {func(c obj) { section(c, "System")["parent"] = obj{"name": "sys", "help": "x", "hidden": true} }, "fetchhost_cmds.System.parent.hidden"},
	}
	for name, c := range cases {
		r := change(t, func(cm, _, _ obj) { c.edit(cm) })
		if r.err == nil {
			t.Errorf("%s loaded", name)
			continue
		}
		wantField(t, appErr(r), testFiles.Commands, c.field)
	}
	// A section whose commands are all for another platform has a parent
	// that is not available either.
	r := change(t, func(c, _, _ obj) {
		at(c, "fetchhost_cmds")["Win"] = obj{"help": "x", "parent": obj{"name": "win", "help": "x"},
			"commands": obj{"w1": obj{"help": "x", "os_cmd": obj{"windows": []any{"a"}}}}}
	})
	if p := r.db.Resolve("win").Command; p.Available || !p.IsParent {
		t.Errorf("win %+v", p)
	}
}

func TestAnyOSElevate(t *testing.T) {
	yes, no := true, false
	b := &builder{db: &DB{osByID: map[string]*OSCmd{"a": {ID: "a"}, "b": {ID: "b", Elevate: &no}, "c": {ID: "c", Elevate: &yes}}}}
	for ids, want := range map[string]bool{"": false, "a": false, "a,b": false, "a,c": true, "c": true, "missing": false} {
		c := &Command{}
		if ids != "" {
			c.OSIDs = pkgman.Strings_Split(ids, ",")
		}
		if b.anyOSElevate(c) != want {
			t.Errorf("%q: %v", ids, !want)
		}
	}
	// A parent needs sudo when a child's OS command does.
	r := change(t, func(c, _, o obj) {
		osCmds(o)["sys_root"] = obj{"cmd": "id", "header": "x", "elevate": true}
		section(c, "System")["parent"] = obj{"name": "sys", "help": "x"}
		cmds(c, "System")["whoami"] = obj{"help": "x", "os_cmd": obj{"linux": []any{"sys_root"}}}
	})
	if p := r.db.Resolve("sys").Command; !p.Elevate || r.db.Resolve("whoami").Command.Elevate {
		t.Errorf("sys %+v", p)
	}
}

func TestCommands(t *testing.T) {
	db := newSet(t).mustLoad(t, false)
	df := db.Resolve("df").Command
	if df.Help != "Disk usage" || df.Usage != "fh df web1" || df.Section != "Disk" || df.Custom || !df.InParent {
		t.Errorf("df %+v", df)
	}
	if c := db.Resolve("inodes").Command; c.ParentNote != "Run df -i on its own" {
		t.Errorf("inodes %+v", c)
	}
	if c := db.Resolve("ip").Command; !c.Sensitive {
		t.Error("ip not sensitive")
	}
	ok := obj{"help": "x", "os_cmd": obj{"linux": []any{"disk_df"}}}
	cases := map[string]struct {
		name  string
		def   any
		field string
	}{
		"capital":          {"Df2", ok, "fetchhost_cmds.System.commands.Df2"},
		"underscore":       {"df_2", ok, "fetchhost_cmds.System.commands.df_2"},
		"digit first":      {"2df", ok, "fetchhost_cmds.System.commands.2df"},
		"format name":      {"csv", ok, "fetchhost_cmds.System.commands.csv"},
		"format prefix":    {"json-df", ok, "fetchhost_cmds.System.commands.json-df"},
		"no help":          {"x", obj{"os_cmd": obj{"linux": []any{"disk_df"}}}, "fetchhost_cmds.System.commands.x.help"},
		"null":             {"x", nil, "fetchhost_cmds.System.commands.x.help"},
		"no os_cmd":        {"x", obj{"help": "x"}, "fetchhost_cmds.System.commands.x.os_cmd"},
		"empty os_cmd":     {"x", obj{"help": "x", "os_cmd": obj{}}, "fetchhost_cmds.System.commands.x.os_cmd"},
		"unknown platform": {"x", obj{"help": "x", "os_cmd": obj{"bsd": []any{"a"}}}, "fetchhost_cmds.System.commands.x.os_cmd.bsd"},
		"empty list":       {"x", obj{"help": "x", "os_cmd": obj{"darwin": []any{}}}, "fetchhost_cmds.System.commands.x.os_cmd.darwin"},
		"unknown id":       {"x", obj{"help": "x", "os_cmd": obj{"linux": []any{"disk_df", "nope"}}}, "fetchhost_cmds.System.commands.x.os_cmd.linux[1]"},
		"unknown key":      {"x", obj{"help": "x", "os_cmd": obj{"linux": []any{"disk_df"}}, "group": "y"}, "fetchhost_cmds.System.commands.x.group"},
	}
	for name, c := range cases {
		r := change(t, func(cm, _, _ obj) { cmds(cm, "System")[c.name] = c.def })
		if r.err == nil {
			t.Errorf("%s loaded", name)
			continue
		}
		wantField(t, appErr(r), testFiles.Commands, c.field)
	}
	// Names may use dashes and digits after the first letter, and words that
	// only start like a format name.
	for _, name := range []string{"a", "disk-2", "jsonish", "rawdata", "x9-y"} {
		if r := change(t, func(cm, _, _ obj) { cmds(cm, "System")[name] = ok }); r.err != nil {
			t.Errorf("%s: %v", name, r.err)
		}
	}
}

func TestAliases(t *testing.T) {
	db := newSet(t).mustLoad(t, false)
	up := db.Resolve("up").Alias
	if up.Group != "Quick" || pkgman.Strings_Join(up.Run, ",") != "uptime" || up.Usage != "fh up web1" {
		t.Errorf("up %+v", up)
	}
	if q := db.Resolve("Quick").Section; !q.AliasGroup || pkgman.Strings_Join(q.Commands, ",") != "check,old,up" {
		t.Errorf("Quick %+v", q)
	}
	ok := obj{"help": "x", "run": []any{"df"}}
	cases := map[string]struct {
		edit  func(a obj)
		field string
	}{
		"group lowercase":  {func(a obj) { at(a, "alias_cmds")["more"] = obj{"help": "x", "commands": obj{"m": ok}} }, "alias_cmds.more"},
		"group is section": {func(a obj) { at(a, "alias_cmds")["Disk"] = obj{"help": "x", "commands": obj{"m": ok}} }, "alias_cmds.Disk"},
		"group no help":    {func(a obj) { at(a, "alias_cmds")["More"] = obj{"commands": obj{"m": ok}} }, "alias_cmds.More.help"},
		"group empty":      {func(a obj) { at(a, "alias_cmds")["More"] = obj{"help": "x", "commands": obj{}} }, "alias_cmds.More.commands"},
		"group null":       {func(a obj) { at(a, "alias_cmds")["More"] = nil }, "alias_cmds.More.help"},
		"bad name":         {func(a obj) { aliases(a)["Up2"] = ok }, "alias_cmds.Quick.commands.Up2"},
		"format name":      {func(a obj) { aliases(a)["raw"] = ok }, "alias_cmds.Quick.commands.raw"},
		"no help":          {func(a obj) { aliases(a)["x"] = obj{"run": []any{"df"}} }, "alias_cmds.Quick.commands.x.help"},
		"null alias":       {func(a obj) { aliases(a)["x"] = nil }, "alias_cmds.Quick.commands.x.help"},
		"no run":           {func(a obj) { aliases(a)["x"] = obj{"help": "x", "run": []any{}} }, "alias_cmds.Quick.commands.x.run"},
		"run missing":      {func(a obj) { aliases(a)["x"] = obj{"help": "x", "run": []any{"df", "nope"}} }, "alias_cmds.Quick.commands.x.run[1]"},
		"run alias":        {func(a obj) { aliases(a)["x"] = obj{"help": "x", "run": []any{"up"}} }, "alias_cmds.Quick.commands.x.run[0]"},
		"run internal":     {func(a obj) { aliases(a)["x"] = obj{"help": "x", "run": []any{"help"}} }, "alias_cmds.Quick.commands.x.run[0]"},
		"group field":      {func(a obj) { aliases(a)["x"] = obj{"help": "x", "run": []any{"df"}, "group": "Quick"} }, "alias_cmds.Quick.commands.x.group"},
	}
	for name, c := range cases {
		r := change(t, func(_, a, _ obj) { c.edit(a) })
		if r.err == nil {
			t.Errorf("%s loaded", name)
			continue
		}
		wantField(t, appErr(r), testFiles.Alias, c.field)
	}
	// An alias may run a parent.
	if r := change(t, func(_, a, _ obj) { aliases(a)["all"] = obj{"help": "x", "run": []any{"disk"}} }); r.err != nil {
		t.Errorf("parent: %v", r.err)
	}
}

func TestDeprecated(t *testing.T) {
	db := newSet(t).mustLoad(t, false)
	if db.Resolve("ipaddr").Command.Deprecated != "ip" || db.Resolve("old").Alias.Deprecated != "up" {
		t.Error("deprecated not loaded")
	}
	// A command may point at an alias, and an alias at a command.
	if r := change(t, func(c, a, _ obj) {
		cmds(c, "System")["ipaddr"].(obj)["deprecated"] = "up"
		aliases(a)["old"].(obj)["deprecated"] = "df"
	}); r.err != nil {
		t.Errorf("cross: %v", r.err)
	}
	for target, field := range map[string]string{"nope": "fetchhost_cmds.System.commands.ipaddr.deprecated", "ipaddr": "fetchhost_cmds.System.commands.ipaddr.deprecated", "help": "fetchhost_cmds.System.commands.ipaddr.deprecated"} {
		r := change(t, func(c, _, _ obj) { cmds(c, "System")["ipaddr"].(obj)["deprecated"] = target })
		if r.err == nil {
			t.Errorf("%s loaded", target)
			continue
		}
		wantField(t, appErr(r), testFiles.Commands, field)
	}
	for _, target := range []string{"nope", "old", "Disk"} {
		r := change(t, func(_, a, _ obj) { aliases(a)["old"].(obj)["deprecated"] = target })
		e := appErr(r)
		if e == nil || e.ID != "dbman.invalid_field" || e.Args["file"] != testFiles.Alias {
			t.Errorf("alias %s: %v", target, r.err)
		}
	}
}

func TestTargetExists(t *testing.T) {
	b := &builder{db: &DB{commands: map[string]*Command{"a": {}}, aliases: map[string]*Alias{"b": {}}}}
	for target, want := range map[string]bool{"a": true, "b": true, "c": false, "self": false} {
		if b.targetExists(target, "self") != want {
			t.Errorf("%s", target)
		}
	}
	if b.targetExists("a", "a") {
		t.Error("self target")
	}
}

func TestRemoveCommand(t *testing.T) {
	b := &builder{names: map[string]string{"p": "x", "a": "x", "b": "x", "lone": "x"}, db: &DB{
		commands: map[string]*Command{
			"p": {Name: "p", IsParent: true, Children: []string{"a", "b"}},
			"a": {Name: "a", Section: "S"}, "b": {Name: "b", Section: "S"},
			"lone": {Name: "lone", Section: "gone"},
		},
		sections: map[string]*Section{"S": {Name: "S", Parent: "p", Commands: []string{"a", "b"}}},
	}}
	b.removeCommand(b.db.commands["a"])
	if b.db.commands["a"] != nil || b.names["a"] != "" || pkgman.Strings_Join(b.db.sections["S"].Commands, ",") != "b" ||
		pkgman.Strings_Join(b.db.commands["p"].Children, ",") != "b" {
		t.Errorf("after a: %+v", b.db.sections["S"])
	}
	b.removeCommand(b.db.commands["b"])
	if b.db.commands["p"] != nil || b.names["p"] != "" || b.db.sections["S"] != nil {
		t.Error("the empty parent and section stayed")
	}
	// A command whose section is gone.
	b.removeCommand(b.db.commands["lone"])
	if b.db.commands["lone"] != nil {
		t.Error("lone stayed")
	}
}

func TestWithout(t *testing.T) {
	for in, want := range map[string]string{"a,b,c": "a,c", "b": "", "a": "a", "b,b,a": "a", "": ""} {
		var list []string
		if in != "" {
			list = pkgman.Strings_Split(in, ",")
		}
		if got := pkgman.Strings_Join(without(list, "b"), ","); got != want {
			t.Errorf("without(%q) = %q", in, got)
		}
	}
}

func TestNameRules(t *testing.T) {
	for s, ok := range map[string]bool{"Disk": true, "D": true, "My-Tools2": true, "": false, "disk": false, "My_Tools": false, "1A": false, "A b": false, "Ä": false} {
		if isSectionName(s) != ok {
			t.Errorf("isSectionName(%q)", s)
		}
	}
	for s, ok := range map[string]bool{"df": true, "d": true, "disk-2": true, "": false, "Df": false, "df_2": false, "-df": false, "2df": false, "d f": false} {
		if isCommandName(s) != ok {
			t.Errorf("isCommandName(%q)", s)
		}
	}
	for s, ok := range map[string]bool{"disk_df": true, "a": true, "a1_b2": true, "": false, "Disk": false, "disk-df": false, "_a": false, "1a": false} {
		if isOSID(s) != ok {
			t.Errorf("isOSID(%q)", s)
		}
	}
	b := &builder{}
	for name, ok := range map[string]bool{"df": true, "json": false, "jsonx": true, "json-x": false, "xml": false, "toml-a": false, "csv": false, "raw": false, "yaml-": false, "Df": false} {
		if err := b.checkName(name, "p", "f"); (err == nil) != ok {
			t.Errorf("checkName(%q): %v", name, err)
		}
	}
}

func TestFileProblem(t *testing.T) {
	b := &builder{db: &DB{}}
	e := invalid("f", "x", "bad")
	if b.fileProblem("f", false, e) != e || len(b.db.Warnings) != 0 {
		t.Error("managed")
	}
	if b.fileProblem("f", true, e) != nil || len(b.db.Warnings) != 1 || b.db.Warnings[0].Args["name"] != "(whole file)" {
		t.Error("custom")
	}
}

func TestDangerManaged(t *testing.T) {
	// A managed OS command that fails the check rejects the load.
	r := change(t, func(_, _, o obj) { osCmds(o)["wipe"] = obj{"cmd": "rm -rf /tmp/x", "header": "x"} })
	e := appErr(r)
	if e == nil || e.ID != "dbman.danger_command" || e.Args["name"] != "wipe" || e.Args["file"] != testFiles.OSLinux || e.Args["match"] != "rm" || e.Args["reason"] == "" {
		t.Fatalf("%v %v", r.err, argsOf(e))
	}
	// A full path to a custom script is only allowed in custom files.
	r = change(t, func(_, _, o obj) {
		osCmds(o)["tool"] = obj{"cmd": "/usr/local/libexec/fetchhost/check-disk", "header": "x"}
	})
	if e := appErr(r); e == nil || e.ID != "dbman.danger_command" {
		t.Errorf("custom path in managed: %v", r.err)
	}
	if err := dangerCheck("/usr/local/libexec/fetchhost/check-disk", "x", "f", true); err != nil {
		t.Errorf("custom path in custom: %v", err)
	}
	if err := dangerCheck("ls -l", "x", "f", false); err != nil {
		t.Errorf("ls: %v", err)
	}
	err := dangerCheck("cat $(whoami)", "x", "f", true)
	wantID(t, err, "dbman.danger_command")
	if err.Args["file"] != "f" || err.Args["match"] != "$(" {
		t.Errorf("args %v", err.Args)
	}
}

func TestEchoCommand(t *testing.T) {
	if EchoCommand("plain") != "echo 'plain'" || EchoCommand("it's") != `echo 'it'\''s'` || EchoCommand("") != "echo ''" {
		t.Error("quoting")
	}
	if _, err := pkgman.OS_Stat("/bin/sh"); err != nil {
		t.Skip("needs /bin/sh")
	}
	dir := t.TempDir()
	marker := pkgman.Path_filepath_Join(dir, "ran")
	notes := []string{
		"plain note", "it's here", `say "hi"`, "a $HOME b", "${PATH}", "`touch " + marker + "`", "$(touch " + marker + ")",
		"a; touch " + marker, "'; touch " + marker + "; '", "line one\nline two", "a && touch " + marker,
		"a | touch " + marker, "trailing \\", "{a,b} *", "tab\there", "'''", `\'`,
	}
	for _, note := range notes {
		cmd := EchoCommand(note)
		if err := dangerCheck(cmd, "x", "f", false); err != nil {
			t.Errorf("%q refused: %v", note, err)
		}
		out, err := pkgman.OS_exec_CommandContext(pkgman.Context_Background(), "/bin/sh", "-c", cmd).Output()
		if err != nil || string(out) != note+"\n" {
			t.Errorf("%q printed %q (%v)", note, out, err)
		}
	}
	if _, err := pkgman.OS_Stat(marker); err == nil {
		t.Error("a note ran a command")
	}
}

func TestDangerParentNote(t *testing.T) {
	// A parent note is checked as the echo it becomes; any text is quoted,
	// so even shell-looking notes load.
	r := change(t, func(c, _, _ obj) { cmds(c, "Disk")["inodes"].(obj)["parent_note"] = "$(id); `id` 'x' && rm -rf /" })
	if r.err != nil {
		t.Errorf("%v", r.err)
	}
}
