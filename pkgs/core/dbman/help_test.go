package dbman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

func TestHelpTree(t *testing.T) {
	db := newSet(t).withCustom(t).mustLoad(t, true)
	var got []string
	for _, s := range db.HelpTree() {
		var entries []string
		for _, e := range s.Entries {
			entries = append(entries, e.Name)
		}
		got = append(got, s.Name+":"+pkgman.Strings_Join(entries, ","))
		if s.Note != "" {
			t.Errorf("%s note %q", s.Name, s.Note)
		}
	}
	// Sections A to Z; the parent first, then A to Z; hidden ones left out.
	want := "Custom_Tools:load,mycheck|Disk:disk,df,du,inodes,winonly|Quick:check,up|System:ip,ipaddr,uptime"
	if pkgman.Strings_Join(got, "|") != want {
		t.Errorf("%s", pkgman.Strings_Join(got, "|"))
	}
	tree := db.HelpTree()
	if !tree[0].Custom || tree[0].Help != "My tools" || tree[1].Custom || tree[1].Help != "Disk checks" || !tree[2].AliasGroup || tree[1].AliasGroup {
		t.Errorf("flags %+v", tree[:3])
	}
	if e := tree[1].Entries[0]; !e.IsParent || e.Kind != CommandKind || e.Help != "Run every disk check" {
		t.Errorf("parent %+v", e)
	}
	if e := tree[2].Entries[1]; e.Kind != AliasKind || e.Usage != "fh up web1" {
		t.Errorf("alias %+v", e)
	}
	if e := tree[3].Entries[1]; e.Deprecated != "ip" {
		t.Errorf("deprecated %+v", e)
	}
	// A hidden parent is left out and its commands stay.
	r := change(t, func(c, _, _ obj) { section(c, "Disk")["parent"].(obj)["help"] = "x" })
	r.db.commands["disk"].Hidden = true
	if e := r.db.HelpTree()[0].Entries[0]; e.Name != "df" {
		t.Errorf("hidden parent: %s", e.Name)
	}
	if len((&DB{}).HelpTree()) != 0 {
		t.Error("empty tree")
	}
}

func TestDescribe(t *testing.T) {
	db := newSet(t).withCustom(t).mustLoad(t, true)
	cases := map[string]HelpEntry{
		"df":     {Kind: CommandKind, Name: "df", Help: "Disk usage", Usage: "fh df web1"},
		"disk":   {Kind: CommandKind, Name: "disk", Help: "Run every disk check", IsParent: true},
		"solo":   {Kind: CommandKind, Name: "solo", Help: "Not in the parent", Hidden: true},
		"ipaddr": {Kind: CommandKind, Name: "ipaddr", Help: "Old name", Deprecated: "ip"},
		"load":   {Kind: CommandKind, Name: "load", Help: "Load", Custom: true},
		"up":     {Kind: AliasKind, Name: "up", Help: "uptime", Usage: "fh up web1"},
		"old":    {Kind: AliasKind, Name: "old", Help: "old alias", Deprecated: "up", Hidden: true},
	}
	for name, want := range cases {
		if got, ok := db.Describe(name); !ok || got != want {
			t.Errorf("%s: %+v", name, got)
		}
	}
	for _, name := range []string{"Disk", "Quick", "help", "nope", ""} {
		if e, ok := db.Describe(name); ok || e != (HelpEntry{}) {
			t.Errorf("%s: %+v", name, e)
		}
	}
}
