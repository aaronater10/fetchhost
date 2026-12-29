package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

func TestInternalCommands(t *testing.T) {
	want := map[string]ArgRule{
		"help": ArgOptional, "version": ArgNone, "install": ArgOptional, "update": ArgNone, "version-list": ArgNone,
		"version-rollback": ArgNone, "version-switch": ArgRequired, "version-remove": ArgRequired, "init": ArgNone, "init-shortcut": ArgNone,
		"user-add": ArgRequired, "user-update": ArgOptional, "user-reset": ArgOptional, "user-remove": ArgRequired,
		"user-remove-all": ArgNone, "user-list": ArgNone, "user-default": ArgRequired,
		"db-version": ArgNone, "db-update": ArgNone, "db-rollback": ArgNone, "db-status": ArgNone, "db-list": ArgNone,
		"db-switch": ArgRequired, "raw": ArgNone, "json": ArgNone, "yaml": ArgNone, "csv": ArgNone,
	}
	list := InternalCommands()
	if len(list) != len(want) {
		t.Errorf("%d commands, want %d", len(list), len(want))
	}
	seen := map[string]bool{}
	for _, c := range list {
		rule, ok := want[c.Name]
		if !ok || c.Args != rule || c.Help == "" || seen[c.Name] {
			t.Errorf("%+v", c)
		}
		seen[c.Name] = true
		formats := c.Name == "raw" || c.Name == "json" || c.Name == "yaml" || c.Name == "csv"
		if c.DocOnly != formats {
			t.Errorf("%s DocOnly %v", c.Name, c.DocOnly)
		}
		if c.NeedsDB != (c.Name == "help") {
			t.Errorf("%s NeedsDB %v", c.Name, c.NeedsDB)
		}
		if f, ok := FindInternal(c.Name); !ok || f != c {
			t.Errorf("FindInternal(%q)", c.Name)
		}
	}
	// A copy: changing it does not change the registry.
	list[0].Name = "changed"
	if InternalCommands()[0].Name != "help" {
		t.Error("the registry was changed through the copy")
	}
	for _, name := range []string{"", "HELP", "toml", "nope", "help "} {
		if _, ok := FindInternal(name); ok {
			t.Errorf("FindInternal(%q) found", name)
		}
	}
}

func TestReservedNames(t *testing.T) {
	names := ReservedNames()
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	for _, c := range InternalCommands() {
		if !have[c.Name] {
			t.Errorf("%s not reserved", c.Name)
		}
	}
	if !have["toml"] || !have["xml"] || len(names) != len(InternalCommands())+2 {
		t.Errorf("reserved %v", names)
	}
}

func TestCheckArg(t *testing.T) {
	find := func(name string) InternalCmd {
		c, _ := FindInternal(name)
		return c
	}
	cases := []struct {
		cmd, value, id string
	}{
		{"version", "", ""}, {"version", "  ", ""}, {"version", "x", "argman.cannot_use_internal"},
		{"help", "", ""}, {"help", "all", ""}, {"user-update", "alice", ""},
		{"version-switch", "0.2.0", ""}, {"version-switch", "", "argman.arg_missing"}, {"version-switch", " \t", "argman.arg_missing"},
		{"db-switch", "v0.1.0", ""}, {"user-add", "", "argman.arg_missing"},
		{"json", "", "argman.cannot_use_internal"}, {"raw", "x", "argman.cannot_use_internal"},
	}
	for _, c := range cases {
		err := find(c.cmd).CheckArg(c.value)
		if c.id == "" && err != nil || c.id != "" && (err == nil || err.ID != c.id || err.Args["item"] != c.cmd) {
			t.Errorf("%s %q: %v", c.cmd, c.value, err)
		}
	}
}

func TestHandlerTable(t *testing.T) {
	for _, c := range InternalCommands() {
		h, ok := c.Handler()
		if ok != !c.DocOnly || ok && h == nil {
			t.Errorf("%s: handler %v", c.Name, ok)
		}
	}
	for name := range handlers {
		if _, ok := FindInternal(name); !ok {
			t.Errorf("handler %q has no command", name)
		}
	}
	if pkgman.Strings_Join(PlainErrorNames(), ",") != "argman.breaking_no_terminal,argman.confirm_no_terminal,argman.install_no_terminal,argman.nothing_changed" {
		t.Errorf("plain %v", PlainErrorNames())
	}
}

// PlainErrorNames lists PlainErrors A to Z.
func PlainErrorNames() []string {
	var out []string
	for id, on := range PlainErrors {
		if on {
			out = append(out, id)
		}
	}
	pkgman.Sort_Strings(out)
	return out
}
