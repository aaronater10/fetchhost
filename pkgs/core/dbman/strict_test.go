package dbman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

func TestCheckShape(t *testing.T) {
	s := &shape{keys: map[string]*shape{
		"name": nil, "any": nil, "list": nil,
		"inner": fields("a", "b"),
		"each":  {each: fields("x")},
	}}
	good := []string{
		`{}`,
		`{"name": "x", "any": {"whatever": [1, {"deep": true}]}, "list": [1, 2]}`,
		`{"inner": {"a": 1}, "each": {"k1": {"x": 1}, "k2": {}}}`,
		` {"name": "x"} ` + "\n",
		`{"each": {"k": "not an object is fine here"}}`,
		`{"inner": "the walker leaves types to the decoder"}`,
	}
	for _, in := range good {
		if fe := checkShape([]byte(in), s); fe != nil {
			t.Errorf("%s: %s %s", in, fe.path, fe.detail)
		}
	}
	bad := map[string][2]string{
		`{"bogus": 1}`:                                 {"bogus", "unknown key"},
		`{"inner": {"c": 1}}`:                          {"inner.c", "unknown key"},
		`{"each": {"k": {"y": 1}}}`:                    {"each.k.y", "unknown key"},
		`{"name": 1, "name": 2}`:                       {"name", "this key appears more than once"},
		`{"inner": {"a": 1, "a": 1}}`:                  {"inner.a", "this key appears more than once"},
		`{"any": {"q": 1, "q": 2}}`:                    {"any.q", "this key appears more than once"},
		`{"list": [{"r": 1, "r": 2}]}`:                 {"list[0].r", "this key appears more than once"},
		`{"list": [1, {"s": [{}, {"t": 1, "t": 1}]}]}`: {"list[1].s[1].t", "this key appears more than once"},
		`{} {}`:           {"(file)", "extra data after the end"},
		`{"name": "x"} x`: {"(file)", "extra data after the end"},
	}
	for in, want := range bad {
		fe := checkShape([]byte(in), s)
		if fe == nil || fe.path != want[0] || fe.detail != want[1] {
			t.Errorf("%s: %v, want %v", in, fe, want)
		}
	}
	// Broken JSON, comments and trailing commas are refused.
	for _, in := range []string{
		``, `{`, `{"name": }`, `{"name": 1,}`, `// note` + "\n{}", `{"name": 1 /* note */}`, `{"inner": {"a": [1,]}}`,
		`{"inner": {"a": 1}`, `{"inner": {"a" 1}}`, `{"list": [1 2]}`, `{'name': 1}`, `{name: 1}`,
	} {
		fe := checkShape([]byte(in), s)
		if fe == nil || !pkgman.Strings_HasPrefix(fe.detail, "not valid JSON: ") {
			t.Errorf("%q: %v", in, fe)
		}
	}
	// A nil shape accepts any keys but still refuses repeats.
	if fe := checkShape([]byte(`{"a": {"b": 1}}`), nil); fe != nil {
		t.Errorf("nil shape: %v", fe)
	}
	if fe := checkShape([]byte(`{"a": 1, "a": 2}`), nil); fe == nil || fe.path != "a" {
		t.Errorf("nil shape repeat: %v", fe)
	}
}

func TestDecodeStrict(t *testing.T) {
	var f commandFile
	cases := map[string][2]string{
		`{"fetchhost_cmds": {"Disk": {"help": 5}}}`:                                      {"fetchhost_cmds.Disk.help", "must be text"},
		`{"db_schema": "two"}`:                                                           {"db_schema", "must be a whole number"},
		`{"fetchhost_cmds": {"Disk": {"commands": {"df": {"hidden": "yes"}}}}}`:          {"fetchhost_cmds.Disk.commands.df.hidden", "must be true or false"},
		`{"fetchhost_cmds": {"Disk": {"commands": {"df": {"os_cmd": {"linux": "x"}}}}}}`: {"fetchhost_cmds.Disk.commands.df.os_cmd.linux", "must be a list"},
		`{"fetchhost_cmds": []}`:                                                         {"fetchhost_cmds", "must be an object"},
		`{"defaults": {"timeout_sec": 1.5}}`:                                             {"defaults.timeout_sec", "must be a whole number"},
		`{"defaults": {"err_match": [1]}}`:                                               {"defaults.err_match.0", "must be text"},
		`{"bogus": 1}`:                                                                   {"bogus", "unknown key"},
		`{"disclaimer": ["x"]}`:                                                          {"disclaimer", "unknown key"},
	}
	for in, want := range cases {
		fe := decodeStrict([]byte(in), commandFileShape(false), &f)
		if fe == nil || fe.path != want[0] || fe.detail != want[1] {
			t.Errorf("%s: %v, want %v", in, fe, want)
		}
	}
	// The disclaimer is allowed in a custom file only.
	if fe := decodeStrict([]byte(`{"disclaimer": ["x"]}`), commandFileShape(true), &f); fe != nil {
		t.Errorf("custom disclaimer: %v", fe)
	}
	// A value too big for its field.
	if fe := decodeStrict([]byte(`{"db_schema": 99999999999999999999}`), commandFileShape(false), &f); fe == nil || fe.path != "db_schema" {
		t.Errorf("overflow: %v", fe)
	}
}

func TestDecodeOSFile(t *testing.T) {
	f, fe := decodeOSFile([]byte(`{"linux_db_version": "1.0.0", "linux_cmds": {"a": {"cmd": "ls", "header": "A", "elevate": true, "timeout_sec": 5}}}`), "linux", false)
	if fe != nil || f.Version != "1.0.0" || f.Cmds["a"].Cmd != "ls" || !*f.Cmds["a"].Elevate || *f.Cmds["a"].TimeoutSec != 5 {
		t.Fatalf("good: %+v %v", f, fe)
	}
	if f, fe := decodeOSFile([]byte(`{}`), "linux", false); fe != nil || f.Version != "" || f.Cmds != nil {
		t.Errorf("empty: %+v %v", f, fe)
	}
	cases := map[string][2]string{
		`{"linux_db_version": 5}`:                                {"linux_db_version", "must be text"},
		`{"linux_cmds": []}`:                                     {"linux_cmds", "has the wrong type"},
		`{"linux_cmds": {"a": {"cmd": 5}}}`:                      {"linux_cmds.a.cmd", "has the wrong type"},
		`{"linux_cmds": {"a": {"elevate": "no"}}}`:               {"linux_cmds.a.elevate", "has the wrong type"},
		`{"linux_cmds": {"a": {"shell": "bash"}}}`:               {"linux_cmds.a.shell", "unknown key"},
		`{"windows_cmds": {}}`:                                   {"windows_cmds", "unknown key"},
		`{"linux_cmds": {"a": {}, "a": {}}}`:                     {"linux_cmds.a", "this key appears more than once"},
		`{"disclaimer": []}`:                                     {"disclaimer", "unknown key"},
		`{"linux_cmds": {"a": {"cmd": "ls"}}, "linux_cmds": {}}`: {"linux_cmds", "this key appears more than once"},
	}
	for in, want := range cases {
		_, fe := decodeOSFile([]byte(in), "linux", false)
		if fe == nil || fe.path != want[0] || fe.detail != want[1] {
			t.Errorf("%s: %v, want %v", in, fe, want)
		}
	}
	if _, fe := decodeOSFile([]byte(`{"disclaimer": ["x"]}`), "linux", true); fe != nil {
		t.Errorf("custom disclaimer: %v", fe)
	}
	if _, fe := decodeOSFile([]byte(`{"darwin_cmds": {}}`), "darwin", false); fe != nil {
		t.Errorf("platform keys: %v", fe)
	}
}

func TestStrictHelpers(t *testing.T) {
	for kind, want := range map[string]string{
		"string": "text", "bool": "true or false", "int": "a whole number", "slice": "a list",
		"map": "an object", "struct": "an object", "ptr": "an object", "float64": "float64",
	} {
		if got := typeName(kind); got != want {
			t.Errorf("typeName(%s) = %s", kind, got)
		}
	}
	if join("", "a") != "a" || join("a", "b") != "a.b" || join("a.b", "c") != "a.b.c" {
		t.Error("join")
	}
	if orFile("") != "(file)" || orFile("a") != "a" {
		t.Error("orFile")
	}
	e := invalid("f.fhdb", "a.b", "bad")
	if e.ID != "dbman.invalid_field" || e.Args["file"] != "f.fhdb" || e.Args["field"] != "a.b" || e.Cause.Error() != "bad" {
		t.Errorf("invalid: %v", e)
	}
	fe := &fieldError{"x.y", "nope"}
	if fe.Error() != "nope" {
		t.Error("Error")
	}
	if a := fe.appError("g.fhdb"); a.Args["file"] != "g.fhdb" || a.Args["field"] != "x.y" || a.Cause.Error() != "nope" {
		t.Errorf("appError: %v", a)
	}
	s := fields("a", "b")
	if len(s.keys) != 2 || s.each != nil {
		t.Error("fields")
	}
	if _, ok := s.keys["a"]; !ok {
		t.Error("fields keys")
	}
}
