package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

// pipedFile is a file holding data, which Collect sees as piped stdin.
func pipedFile(t *testing.T, data string) *pkgman.OS_File {
	t.Helper()
	path := pkgman.Path_filepath_Join(t.TempDir(), "stdin")
	if err := pkgman.OS_WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := pkgman.OS_Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

// unread is what is left to read on stdin.
func unread(t *testing.T, f *pkgman.OS_File) string {
	t.Helper()
	data, err := pkgman.IO_ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCollectArgs(t *testing.T) {
	cases := []struct {
		args         []string
		action, targ string
	}{
		{[]string{"uptime"}, "uptime", ""},
		{[]string{"uptime", "web1,web2"}, "uptime", "web1,web2"},
		{[]string{"json=uptime", "alice@web=3:2200"}, "json=uptime", "alice@web=3:2200"},
		{[]string{"uptime", "web=3-"}, "uptime", "web=3-"},
		{[]string{"uptime", "web1:22-"}, "uptime", "web1:22-"},
		{[]string{"uptime", ""}, "uptime", ""},
		{[]string{"help", "all"}, "help", "all"},
		{[]string{"a-b", "c-d"}, "a-b", "c-d"},
	}
	for _, c := range cases {
		raw, err := Collect(c.args, nil)
		if err != nil || raw.Action != c.action || raw.TargetArg != c.targ || raw.FromStdin {
			t.Errorf("Collect(%q) = %+v %v", c.args, raw, err)
		}
	}
	for _, args := range [][]string{
		nil, {}, {""}, {"a", "b", "c"}, {"-h"}, {"--help"}, {"uptime", "-x"}, {"uptime-"}, {"uptime", "web1-"}, {"-", "web1"},
	} {
		_, err := Collect(args, nil)
		wantID(t, err, "argman.usage")
	}
}

func TestCollectStdin(t *testing.T) {
	// Piped stdin with no action.
	_, err := Collect(nil, pipedFile(t, "web1"))
	wantID(t, err, "argman.stdin_args")

	// Read when there is no typed target.
	f := pipedFile(t, "web1\nweb2 web3\n")
	raw, err := Collect([]string{"uptime"}, f)
	if err != nil || raw.TargetArg != "web1,web2,web3" || !raw.FromStdin {
		t.Errorf("piped: %+v %v", raw, err)
	}

	// Left alone with a typed target, and for internal commands.
	for _, args := range [][]string{{"uptime", "web9"}, {"help"}, {"version"}, {"db-update"}, {"version-switch"}} {
		f := pipedFile(t, "web1\n")
		raw, err := Collect(args, f)
		if err != nil || raw.FromStdin || unread(t, f) != "web1\n" {
			t.Errorf("%q read stdin: %+v %v", args, raw, err)
		}
	}

	// A capital first letter makes a section name, not the internal command,
	// so stdin is read.
	if raw, err := Collect([]string{"HELP"}, pipedFile(t, "web1\n")); err != nil || !raw.FromStdin {
		t.Errorf("HELP: %+v %v", raw, err)
	}

	// Empty input gives no target.
	raw, err = Collect([]string{"uptime"}, pipedFile(t, " \n\n"))
	if err != nil || raw.TargetArg != "" || raw.FromStdin {
		t.Errorf("empty: %+v %v", raw, err)
	}

	// A terminal-like device is not read.
	null, oerr := pkgman.OS_Open("/dev/null")
	if oerr == nil {
		defer null.Close()
		if raw, err := Collect([]string{"uptime"}, null); err != nil || raw.FromStdin || raw.TargetArg != "" {
			t.Errorf("char device: %+v %v", raw, err)
		}
		if isPiped(null) {
			t.Error("/dev/null counted as piped")
		}
	}
	if isPiped(nil) {
		t.Error("nil counted as piped")
	}

	// A closed file cannot be checked, so it is not piped.
	closed := pipedFile(t, "web1")
	closed.Close()
	if raw, err := Collect([]string{"uptime"}, closed); err != nil || raw.FromStdin {
		t.Errorf("closed: %+v %v", raw, err)
	}

	// A read error.
	dir, derr := pkgman.OS_Open(t.TempDir())
	if derr != nil {
		t.Fatal(derr)
	}
	defer dir.Close()
	_, err = Collect([]string{"uptime"}, dir)
	wantID(t, err, "argman.stdin_read")
}

func TestBadDash(t *testing.T) {
	for in, bad := range map[string]bool{
		"-x": true, "-": true, "up-": true, "a-b": false, "web=3-": false, "web1:22-": false, "": false, "web-1": false, "--": true,
	} {
		if badDash(in) != bad {
			t.Errorf("badDash(%q) = %v", in, !bad)
		}
	}
}

func TestParseStdin(t *testing.T) {
	cases := map[string]string{
		"":                                "",
		"  \n\t ":                         "",
		"web1":                            "web1",
		"web1\nweb2  web3\r\n":            "web1,web2,web3",
		`"web1" 'web2'`:                   "web1,web2",
		`["web1", "web2"]`:                "web1,web2",
		`["web1 web2", "web3"]`:           "web1,web2,web3",
		`[]`:                              "",
		`{"web2": 1, "web1": {"a": [1]}}`: "web2,web1",
		`{}`:                              "",
		"- web1\n- web2\n":                "web1,web2",
		"- web1\n- ~\n- web2\n":           "web1,web2",
		"web1: x\nweb2:\n  port: 22\n":    "web1,web2",
		"[web1, web2]":                    "web1,web2",
		"[fe80::1]":                       "[fe80::1]",
		"[web1]":                          "web1",
		`[1, 2]`:                          "1,2",
		"null":                            "null",
		"- web1\n---\n- web2\n":           "-,web1,---,-,web2",
		"- [web1, web2]\n":                "-,[web1,,web2]",
		`{"web1": 1`:                      "{web1:,1",
		"alice@web1:2200\nbob@web2=3\n":   "alice@web1:2200,bob@web2=3",
	}
	for in, want := range cases {
		if got := parseStdin([]byte(in)); got != want {
			t.Errorf("parseStdin(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJSONAndYAMLItems(t *testing.T) {
	for in, ok := range map[string]bool{
		`["a"]`: true, `{"a": 1}`: true, `null`: false, `"a"`: false, `[1]`: false, `{"a": 1`: false, `a`: false, `{"a" 1}`: false,
	} {
		if _, got := jsonItems([]byte(in)); got != ok {
			t.Errorf("jsonItems(%q) = %v", in, got)
		}
	}
	for in, ok := range map[string]bool{
		"- a\n": true, "a: 1\n": true, "[a, b]": true, "a": false, "": false, "- [a]\n": false, "a: 1\n---\nb: 2\n": false,
		"[::1]": false, ": :\n  - [": false,
	} {
		if _, got := yamlItems([]byte(in)); got != ok {
			t.Errorf("yamlItems(%q) = %v", in, got)
		}
	}
}
