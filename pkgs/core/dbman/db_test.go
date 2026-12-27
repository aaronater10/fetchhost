package dbman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

func names(cs []*Command) string {
	var out []string
	for _, c := range cs {
		if c == nil {
			out = append(out, "<nil>")
			continue
		}
		out = append(out, c.Name)
	}
	return pkgman.Strings_Join(out, ",")
}

func TestResolve(t *testing.T) {
	db := newSet(t).withCustom(t).mustLoad(t, true)
	for name, kind := range map[string]Kind{
		"help": Internal, "json": Internal, "up": AliasKind, "df": CommandKind, "disk": CommandKind,
		"load": CommandKind, "Disk": SectionKind, "Quick": SectionKind, "Custom_Tools": SectionKind,
		"nope": NotFound, "": NotFound, "DF": NotFound, "disk ": NotFound, "Tools": NotFound,
	} {
		e := db.Resolve(name)
		if e.Kind != kind || e.Name != name {
			t.Errorf("%q: %v", name, e.Kind)
		}
		if (e.Command != nil) != (kind == CommandKind) || (e.Alias != nil) != (kind == AliasKind) || (e.Section != nil) != (kind == SectionKind) {
			t.Errorf("%q: wrong fields %+v", name, e)
		}
	}
	// Loading refuses shared names, so the order is checked on a DB built here.
	hand := &DB{
		internal: map[string]bool{"a": true},
		aliases:  map[string]*Alias{"a": {Name: "a"}, "b": {Name: "b"}},
		commands: map[string]*Command{"a": {}, "b": {}, "c": {}},
		sections: map[string]*Section{"a": {}, "b": {}, "c": {}, "d": {}},
	}
	for name, kind := range map[string]Kind{"a": Internal, "b": AliasKind, "c": CommandKind, "d": SectionKind, "e": NotFound} {
		if got := hand.Resolve(name).Kind; got != kind {
			t.Errorf("order %s: %v", name, got)
		}
	}
}

func TestExpand(t *testing.T) {
	db := newSet(t).mustLoad(t, false)
	for name, want := range map[string]string{
		"df": "df", "solo": "solo", "winonly": "winonly", "disk": "df,du,inodes,winonly",
		"up": "uptime", "check": "df,du,inodes,winonly,ip", "old": "df",
		"help": "", "Disk": "", "Quick": "", "nope": "",
	} {
		if got := names(db.Expand(db.Resolve(name))); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
	// An alias command that is not in the DB runs nothing.
	hand := &DB{commands: map[string]*Command{"x": {Name: "x"}}}
	if got := names(hand.Expand(Entry{Kind: AliasKind, Alias: &Alias{Run: []string{"gone", "x"}}})); got != "x" {
		t.Errorf("gone: %s", got)
	}
	if hand.expandCommand(nil) != nil {
		t.Error("nil command")
	}
}

func TestKindString(t *testing.T) {
	for k, want := range map[Kind]string{NotFound: "not found", Internal: "internal", AliasKind: "alias",
		CommandKind: "command", SectionKind: "section", Kind(99): "not found"} {
		if k.String() != want {
			t.Errorf("%d: %s", k, k.String())
		}
	}
}

func TestVersionsEmpty(t *testing.T) {
	if (&DB{}).Versions() != (Versions{}) {
		t.Error("empty")
	}
}
