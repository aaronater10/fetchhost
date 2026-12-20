package dbman

import pkgman "fetchhost/pkgs"

// HelpEntry is one line of help: a command, parent or alias.
type HelpEntry struct {
	Kind       Kind // CommandKind or AliasKind
	Name       string
	Help       string
	Usage      string
	Deprecated string // name to use instead, or ""
	Hidden     bool
	IsParent   bool
	Custom     bool
}

// HelpSection is a section or alias group with the entries help lists.
type HelpSection struct {
	Name       string
	Help       string
	Custom     bool
	AliasGroup bool
	Entries    []HelpEntry // parent first, then A to Z; hidden ones left out
	Note       string      // text shown below the entries, or ""
}

// HelpTree returns every section and alias group, A to Z by name.
// Nothing in the DB sets this order; it comes from the names.
func (db *DB) HelpTree() []HelpSection {
	tree := make([]HelpSection, 0, len(db.sections))
	for _, name := range sorted(db.sections) {
		sec := db.sections[name]
		hs := HelpSection{Name: sec.Name, Help: sec.Help, Custom: sec.Custom, AliasGroup: sec.AliasGroup}
		if sec.Parent != "" {
			if e, ok := db.Describe(sec.Parent); ok && !e.Hidden {
				hs.Entries = append(hs.Entries, e)
			}
		}
		names := append([]string(nil), sec.Commands...)
		pkgman.Sort_Strings(names)
		for _, n := range names {
			if e, ok := db.Describe(n); ok && !e.Hidden {
				hs.Entries = append(hs.Entries, e)
			}
		}
		tree = append(tree, hs)
	}
	return tree
}

// Describe returns the help for one command, parent or alias, including
// hidden and deprecated ones. Sections and internal names are not entries.
func (db *DB) Describe(name string) (HelpEntry, bool) {
	if a := db.aliases[name]; a != nil {
		return HelpEntry{Kind: AliasKind, Name: a.Name, Help: a.Help, Usage: a.Usage,
			Deprecated: a.Deprecated, Hidden: a.Hidden}, true
	}
	if c := db.commands[name]; c != nil {
		return HelpEntry{Kind: CommandKind, Name: c.Name, Help: c.Help, Usage: c.Usage,
			Deprecated: c.Deprecated, Hidden: c.Hidden, IsParent: c.IsParent, Custom: c.Custom}, true
	}
	return HelpEntry{}, false
}
