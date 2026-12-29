package menuman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// InternalEntry is an internal command as help shows it.
type InternalEntry struct {
	Name, Help string
	IsFormat   bool // an output format, not a command
}

// HelpInput is what the help command needs.
type HelpInput struct {
	DB       *dbman.DB // nil when the DB could not be loaded
	DBError  string    // why the DB could not be loaded
	Internal []InternalEntry
	Arg      string // what was typed after "help"
}

const indent = "  "

// Help builds the help screen for "help", "help all", "help <Section>,..."
// and "help <command>,...".
func Help(in HelpInput) (string, *models.AppError) {
	sections := allSections(in)
	switch in.Arg {
	case "":
		return withNotice(listView(sections, in), anyCustom(sections)), nil
	case "all":
		return withNotice(allView(in), anyCustom(sections)), nil
	}

	var secs []dbman.HelpSection
	var cmds []dbman.HelpEntry
	var names []string
	for _, item := range pkgman.Strings_Split(in.Arg, ",") {
		if item = pkgman.Strings_TrimSpace(item); item == "" {
			continue
		}
		names = append(names, item)
		if isUpper(item[0]) {
			s, ok := findSection(sections, item)
			if !ok {
				return "", notFound(item)
			}
			secs = append(secs, s)
			continue
		}
		e, ok := findCommand(in, pkgman.Strings_ToLower(item))
		if !ok {
			return "", notFound(item)
		}
		cmds = append(cmds, e)
	}
	switch {
	case len(names) == 0:
		return "", notFound(in.Arg)
	case len(secs) > 0 && len(cmds) > 0:
		return "", models.NewAppError("argman.mixed_help_args", nil)
	case len(secs) > 0:
		return withNotice(sectionsView(secs), anyCustom(secs)), nil
	}
	return withNotice(commandsView(names, cmds), anyCustomEntry(cmds)), nil
}

// allSections joins the DB sections and alias groups with the internal
// section, A to Z by name.
func allSections(in HelpInput) []dbman.HelpSection {
	out := append(dbSections(in), internalSection(in.Internal))
	sortSections(out)
	return out
}

// dbSections holds the DB sections and alias groups, A to Z by name.
func dbSections(in HelpInput) []dbman.HelpSection {
	if in.DB == nil {
		return nil
	}
	out := in.DB.HelpTree()
	sortSections(out)
	return out
}

func sortSections(s []dbman.HelpSection) {
	pkgman.Sort_Slice(s, func(i, j int) bool { return s[i].Name < s[j].Name })
}

// internalSection holds every command built into the app, with the output
// formats listed below them.
func internalSection(internal []InternalEntry) dbman.HelpSection {
	sec := dbman.HelpSection{Name: "Internal", Help: "Internal fetchhost commands"}
	var formats [][2]string
	for _, c := range internal {
		if c.IsFormat {
			formats = append(formats, [2]string{c.Name, c.Help})
			continue
		}
		sec.Entries = append(sec.Entries, dbman.HelpEntry{Name: c.Name, Help: c.Help, Kind: dbman.Internal})
	}
	pkgman.Sort_Slice(sec.Entries, func(i, j int) bool { return sec.Entries[i].Name < sec.Entries[j].Name })
	pkgman.Sort_Slice(formats, func(i, j int) bool { return formats[i][0] < formats[j][0] })
	sec.Note = render("formats", Columns(indent+indent, formats))
	return sec
}

// listView is "help": the help lines, the examples and one line per section.
func listView(sections []dbman.HelpSection, in HelpInput) string {
	rows := make([][2]string, 0, len(sections))
	for _, s := range sections {
		rows = append(rows, [2]string{s.Name, s.Help})
	}
	text := title("help", true) + "\n\n" + render("help_list", Columns(indent, rows))
	if in.DB == nil {
		text += "\n\n" + render("db_missing", in.DBError)
	}
	return text
}

// allView is "help all": the help lines, the examples, the internal section,
// then every DB section with its commands, or why there is no DB.
func allView(in HelpInput) string {
	db := render("db_missing", in.DBError)
	if in.DB != nil {
		db = sectionBlocks(dbSections(in))
	}
	internal := sectionBlocks([]dbman.HelpSection{internalSection(in.Internal)})
	return title("help", true) + "\n\n" + render("help_all", struct{ Internal, DB string }{internal, db})
}

// sectionsView is "help <Section>,...".
func sectionsView(secs []dbman.HelpSection) string {
	return title("help", true) + "\n\n" + sectionBlocks(secs)
}

func sectionBlocks(secs []dbman.HelpSection) string {
	blocks := make([]string, 0, len(secs))
	for _, s := range secs {
		rows := make([][2]string, 0, len(s.Entries))
		for _, e := range s.Entries {
			rows = append(rows, [2]string{e.Name, entryHelp(e)})
		}
		body := Columns(indent, rows)
		if s.Note != "" {
			body += "\n\n" + s.Note
		}
		blocks = append(blocks, render("section", struct{ Name, Body string }{s.Name, body}))
	}
	return pkgman.Strings_Join(blocks, "\n\n")
}

// commandsView is "help <command>,...": one line each, then any usage text.
func commandsView(names []string, cmds []dbman.HelpEntry) string {
	rows := make([][2]string, 0, len(cmds))
	for _, e := range cmds {
		rows = append(rows, [2]string{e.Name, entryHelp(e)})
	}
	lines := pkgman.Strings_Split(Columns(indent, rows), "\n")
	var b pkgman.Strings_Builder
	b.WriteString(title(pkgman.Strings_Join(names, ","), len(names) > 1) + "\n")
	for i, e := range cmds {
		b.WriteString("\n" + lines[i])
		if u := pkgman.Strings_TrimSpace(e.Usage); u != "" {
			b.WriteString("\n\n" + indentLines(u) + "\n")
		}
	}
	return pkgman.Strings_TrimRight(b.String(), "\n")
}

func entryHelp(e dbman.HelpEntry) string {
	if e.Deprecated != "" {
		return e.Help + " (deprecated: use " + e.Deprecated + ")"
	}
	return e.Help
}

// findSection looks a section up as typed, then in title case.
func findSection(sections []dbman.HelpSection, name string) (dbman.HelpSection, bool) {
	for _, try := range []string{name, tools.TitleCase(name)} {
		for _, s := range sections {
			if s.Name == try {
				return s, true
			}
		}
	}
	return dbman.HelpSection{}, false
}

// findCommand finds an internal command, alias or DB command, hidden ones too.
func findCommand(in HelpInput, name string) (dbman.HelpEntry, bool) {
	for _, c := range in.Internal {
		if c.Name == name {
			return dbman.HelpEntry{Name: c.Name, Help: c.Help, Kind: dbman.Internal}, true
		}
	}
	if in.DB == nil {
		return dbman.HelpEntry{}, false
	}
	return in.DB.Describe(name)
}

func title(names string, plural bool) string {
	return render("title", struct {
		Names  string
		Plural bool
	}{names, plural})
}

func withNotice(text string, custom bool) string {
	if !custom {
		return text
	}
	return text + "\n\n" + NoticeCustomDB()
}

func anyCustom(secs []dbman.HelpSection) bool {
	for _, s := range secs {
		if s.Custom {
			return true
		}
	}
	return false
}

func anyCustomEntry(cmds []dbman.HelpEntry) bool {
	for _, e := range cmds {
		if e.Custom {
			return true
		}
	}
	return false
}

func indentLines(s string) string {
	lines := pkgman.Strings_Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = indent + l
		}
	}
	return pkgman.Strings_Join(lines, "\n")
}

func isUpper(c byte) bool {
	return c >= 'A' && c <= 'Z'
}

func notFound(name string) *models.AppError {
	return models.NewAppError("argman.cmd_not_exist", nil).With("item", name)
}
