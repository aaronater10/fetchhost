package menuman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// InternalEntry is an internal command as help shows it.
type InternalEntry struct {
	Name, Group, Help string
}

// HelpInput is what the help command needs.
type HelpInput struct {
	DB       *dbman.DB // nil when the DB could not be loaded
	DBError  string    // why the DB could not be loaded
	Internal []InternalEntry
	Arg      string // what was typed after "help"
}

// Help text for the groups of internal commands.
var internalGroups = map[string]string{
	"Internal": "Internal fetchhost commands",
	"User":     "Manage accounts",
	"Database": "Show and change the DB version",
	"Formats":  "Output formats for commands",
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
		return withNotice(allView(sections, in), anyCustom(sections)), nil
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
// groups, A to Z by name.
func allSections(in HelpInput) []dbman.HelpSection {
	var out []dbman.HelpSection
	if in.DB != nil {
		out = in.DB.HelpTree()
	}
	byGroup := map[string][]dbman.HelpEntry{}
	for _, c := range in.Internal {
		byGroup[c.Group] = append(byGroup[c.Group], dbman.HelpEntry{Name: c.Name, Help: c.Help, Kind: dbman.Internal})
	}
	for group, help := range internalGroups {
		entries := byGroup[group]
		pkgman.Sort_Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
		out = append(out, dbman.HelpSection{Name: group, Help: help, Entries: entries})
	}
	pkgman.Sort_Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// listView is "help": the usage block and one line per section.
func listView(sections []dbman.HelpSection, in HelpInput) string {
	rows := make([][2]string, 0, len(sections))
	for _, s := range sections {
		rows = append(rows, [2]string{s.Name, s.Help})
	}
	text := title("help", true) + "\n\n" + render("help_top", struct{ Heading string }{"Command Sections:"}) +
		"\n" + Columns(indent, rows)
	return withDBError(text, in)
}

// allView is "help all": the usage block and every section with its commands.
func allView(sections []dbman.HelpSection, in HelpInput) string {
	text := title("help", true) + "\n\n" + render("help_top", struct{ Heading string }{"All Sections & Commands:"}) +
		"\n\n" + sectionBlocks(sections)
	return withDBError(text, in)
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
		if s.Name == "Formats" {
			body += "\n\n" + render("formats_note", nil)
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

func withDBError(text string, in HelpInput) string {
	if in.DB != nil {
		return text
	}
	return text + "\n\n" + render("db_missing", in.DBError)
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
