package dbman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

const customPrefix = "Custom_"

// platforms are the keys os_cmd may use. Only the active one is checked.
var platforms = map[string]bool{"linux": true, "windows": true, "darwin": true}

// typeWords are response types; no name may equal one or start with "<word>-".
var typeWords = []string{"raw", "json", "yaml", "csv", "toml", "xml"}

// loadOS reads an OS command file. In a custom file a bad header or shape
// skips the file and a bad entry skips the entry, but a danger hit still
// rejects the whole load.
func (b *builder) loadOS(data []byte, file string, custom bool) *models.AppError {
	h, err := b.header(data, file)
	if err != nil {
		return b.fileProblem(file, custom, err)
	}
	f, fe := decodeOSFile(data, b.o.Platform, custom)
	if fe != nil {
		return b.fileProblem(file, custom, fe.appError(file))
	}
	if custom {
		b.db.versions.CustomOS = h.ContentVersion
	} else {
		b.db.versions.OS = h.ContentVersion
	}
	base := b.o.Platform + "_cmds"
	for _, id := range sorted(f.Cmds) {
		def := f.Cmds[id]
		path := join(base, id)
		if def == nil {
			def = &osDef{}
		}
		if def.Cmd != "" {
			if err := dangerCheck(def.Cmd, id, file, custom); err != nil {
				return err
			}
		}
		if err := b.checkOS(id, def, path, file, custom); err != nil {
			if custom {
				b.skip(id, file, err)
				continue
			}
			return err
		}
		o := &OSCmd{ID: id, Cmd: def.Cmd, Header: def.Header, Elevate: def.Elevate, Custom: custom}
		if def.TimeoutSec != nil {
			o.TimeoutSec = *def.TimeoutSec
		}
		b.db.osByID[id] = o
	}
	return nil
}

func (b *builder) checkOS(id string, def *osDef, path, file string, custom bool) *models.AppError {
	switch {
	case !isOSID(id):
		return invalid(file, path, "an OS command id must be lowercase letters, digits and _, starting with a letter")
	case custom && b.db.osByID[id] != nil:
		return models.NewAppError("dbman.name_collision", nil).
			With("name", id).With("where", "OS command in the managed DB and in "+file)
	case def.Cmd == "":
		return invalid(file, join(path, "cmd"), "cmd is required")
	case def.Header == "":
		return invalid(file, join(path, "header"), "header is required")
	case def.TimeoutSec != nil && *def.TimeoutSec < 0:
		return invalid(file, join(path, "timeout_sec"), "must be 0 or more")
	}
	return nil
}

// inherited carries values from DB and section defaults down to commands.
type inherited struct {
	elevate  bool
	errMatch []string
	timeout  int
}

func (in inherited) apply(d *defaultsDef, path, file string) (inherited, *models.AppError) {
	if d == nil {
		return in, nil
	}
	if d.Elevate != nil {
		in.elevate = *d.Elevate
	}
	if d.ErrMatch != nil {
		in.errMatch = append([]string(nil), *d.ErrMatch...)
	} else {
		in.errMatch = append([]string(nil), in.errMatch...)
	}
	in.errMatch = append(in.errMatch, d.ErrMatchAdd...)
	if d.TimeoutSec != nil {
		if *d.TimeoutSec < 0 {
			return in, invalid(file, join(path, "timeout_sec"), "must be 0 or more")
		}
		in.timeout = *d.TimeoutSec
	}
	return in, nil
}

// loadCommands reads a command file and its sections.
func (b *builder) loadCommands(data []byte, file string, custom bool) *models.AppError {
	h, err := b.header(data, file)
	if err != nil {
		return b.fileProblem(file, custom, err)
	}
	var f commandFile
	if fe := decodeStrict(data, commandFileShape(custom), &f); fe != nil {
		return b.fileProblem(file, custom, fe.appError(file))
	}
	// Custom commands start from the managed error matches, so a missing
	// script still counts as failed. Other defaults are not shared.
	base, err := inherited{errMatch: b.errMatch}.apply(f.Defaults, "defaults", file)
	if err != nil {
		return b.fileProblem(file, custom, err)
	}
	if !custom {
		b.errMatch = base.errMatch
	}
	if custom {
		b.db.versions.CustomCommands = h.ContentVersion
	} else {
		b.db.versions.Commands = h.ContentVersion
	}
	for _, written := range sectionOrder(f.Sections, custom) {
		if err := b.loadSection(written, f.Sections[written], base, file, custom); err != nil {
			if err.ID == "dbman.danger_command" || !custom {
				return err
			}
			b.skip(written, file, err)
		}
	}
	return nil
}

// sectionOrder lists sections A to Z. In a custom file, names written
// without the Custom_ prefix come first, so "Tools" wins over "Custom_Tools".
func sectionOrder(m map[string]*sectionDef, custom bool) []string {
	names := sorted(m)
	if !custom {
		return names
	}
	var plain, prefixed []string
	for _, n := range names {
		if pkgman.Strings_HasPrefix(n, customPrefix) {
			prefixed = append(prefixed, n)
		} else {
			plain = append(plain, n)
		}
	}
	return append(plain, prefixed...)
}

// loadSection adds one section with its parent and commands. In a custom
// file a bad command is skipped; the section is skipped when nothing is left.
func (b *builder) loadSection(written string, def *sectionDef, base inherited, file string, custom bool) *models.AppError {
	path := join("fetchhost_cmds", written)
	// Custom sections are shown as Custom_<name>; the rule applies to <name>.
	name, check := written, written
	if custom {
		check = pkgman.Strings_TrimPrefix(written, customPrefix)
		name = customPrefix + check
	}
	if !isSectionName(check) {
		return invalid(file, path, "a section name must start with an uppercase letter, then letters, digits or -")
	}
	if def == nil {
		def = &sectionDef{}
	}
	if b.db.sections[name] != nil {
		return models.NewAppError("dbman.name_collision", nil).
			With("name", name).With("where", "two sections in "+file)
	}
	if len(def.Commands) == 0 {
		return invalid(file, join(path, "commands"), "a section needs at least one command")
	}
	in, err := base.apply(def.Defaults, join(path, "defaults"), file)
	if err != nil {
		return err
	}

	// The parent is checked before its children so a bad parent fails early.
	var parent *Command
	if def.Parent != nil {
		ppath := join(path, "parent")
		if err := b.checkName(def.Parent.Name, join(ppath, "name"), file); err != nil {
			return err
		}
		if def.Parent.Help == "" {
			return invalid(file, join(ppath, "help"), "help is required")
		}
		if err := b.claim(def.Parent.Name, "parent in "+file); err != nil {
			return err
		}
		parent = &Command{Name: def.Parent.Name, Help: def.Parent.Help, Section: name, IsParent: true, Custom: custom}
	}

	sec := &Section{Name: name, Help: def.Help, Custom: custom}
	for _, cname := range sorted(def.Commands) {
		c, err := b.loadCommand(cname, def.Commands[cname], in, join(join(path, "commands"), cname), name, file, custom)
		if err != nil {
			if err.ID == "dbman.danger_command" || !custom {
				return err
			}
			b.skip(cname, file, err)
			continue
		}
		b.db.commands[cname] = c
		sec.Commands = append(sec.Commands, cname)
	}
	// release undoes this section's names when it is left out.
	release := func() {
		for _, cname := range sec.Commands {
			delete(b.db.commands, cname)
			delete(b.names, cname)
		}
		if parent != nil {
			delete(b.names, parent.Name)
		}
	}
	if len(sec.Commands) == 0 {
		release()
		return invalid(file, join(path, "commands"), "no usable commands are left in this section")
	}

	if parent != nil {
		for _, cname := range sec.Commands {
			c := b.db.commands[cname]
			if !c.InParent {
				continue
			}
			parent.Children = append(parent.Children, cname)
			parent.Elevate = parent.Elevate || c.Elevate || b.anyOSElevate(c)
			parent.Available = parent.Available || c.Available
		}
		if len(parent.Children) == 0 {
			release()
			return invalid(file, join(path, "parent"), "every command has in_parent false, so the parent has nothing to run")
		}
		b.db.commands[parent.Name] = parent
		sec.Parent = parent.Name
	}
	b.db.sections[name] = sec
	return nil
}

func (b *builder) loadCommand(name string, def *commandDef, in inherited, path, section, file string, custom bool) (*Command, *models.AppError) {
	if def == nil {
		def = &commandDef{}
	}
	if def.ParentNote != "" {
		if err := dangerCheck(EchoCommand(def.ParentNote), name, file, custom); err != nil {
			return nil, err
		}
	}
	if err := b.checkName(name, path, file); err != nil {
		return nil, err
	}
	if def.Help == "" {
		return nil, invalid(file, join(path, "help"), "help is required")
	}
	if len(def.OSCmd) == 0 {
		return nil, invalid(file, join(path, "os_cmd"), "os_cmd needs at least one platform")
	}
	for _, p := range sorted(def.OSCmd) {
		if !platforms[p] {
			return nil, invalid(file, join(join(path, "os_cmd"), p), "unknown platform")
		}
		if len(def.OSCmd[p]) == 0 {
			return nil, invalid(file, join(join(path, "os_cmd"), p), "the list may not be empty")
		}
	}
	ids := def.OSCmd[b.o.Platform]
	for i, id := range ids {
		if b.db.osByID[id] == nil {
			return nil, invalid(file, join(join(path, "os_cmd"), b.o.Platform)+"["+pkgman.Strconv_Itoa(i)+"]",
				"unknown OS command id \""+id+"\"")
		}
	}
	eff, err := in.apply(&defaultsDef{Elevate: def.Elevate, ErrMatch: def.ErrMatch,
		ErrMatchAdd: def.ErrMatchAdd, TimeoutSec: def.TimeoutSec}, path, file)
	if err != nil {
		return nil, err
	}
	if err := b.claim(name, "command in "+file); err != nil {
		return nil, err
	}
	b.paths[name] = path
	return &Command{
		Name: name, Help: def.Help, Usage: def.Usage, Section: section,
		OSIDs: append([]string(nil), ids...), Available: len(ids) > 0,
		Elevate: eff.elevate, Sensitive: def.Sensitive, Hidden: def.Hidden,
		Deprecated: def.Deprecated, InParent: def.InParent == nil || *def.InParent,
		ParentNote: def.ParentNote, ErrMatch: eff.errMatch, TimeoutSec: eff.timeout,
		Custom: custom,
	}, nil
}

// loadAliases reads the alias file. Aliases are managed only, grouped under
// help headings the same way commands are grouped in sections.
func (b *builder) loadAliases(data []byte, file string) *models.AppError {
	h, err := b.header(data, file)
	if err != nil {
		return err
	}
	var f aliasFile
	if fe := decodeStrict(data, aliasFileShape, &f); fe != nil {
		return fe.appError(file)
	}
	b.db.versions.Alias = h.ContentVersion
	for _, group := range sorted(f.Groups) {
		if err := b.loadAliasGroup(group, f.Groups[group], file); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) loadAliasGroup(group string, def *aliasGroupDef, file string) *models.AppError {
	path := join("alias_cmds", group)
	if def == nil {
		def = &aliasGroupDef{}
	}
	switch {
	case !isSectionName(group):
		return invalid(file, path, "a group name must start with an uppercase letter, then letters, digits or -")
	case b.db.sections[group] != nil:
		return invalid(file, path, "a group may not share its name with a section")
	case def.Help == "":
		return invalid(file, join(path, "help"), "help is required")
	case len(def.Aliases) == 0:
		return invalid(file, join(path, "commands"), "a group needs at least one alias")
	}
	sec := &Section{Name: group, Help: def.Help, AliasGroup: true}
	for _, name := range sorted(def.Aliases) {
		a := def.Aliases[name]
		apath := join(join(path, "commands"), name)
		if a == nil {
			a = &aliasDef{}
		}
		if err := b.checkName(name, apath, file); err != nil {
			return err
		}
		switch {
		case a.Help == "":
			return invalid(file, join(apath, "help"), "help is required")
		case len(a.Run) == 0:
			return invalid(file, join(apath, "run"), "run needs at least one command")
		}
		for i, r := range a.Run {
			if b.db.commands[r] == nil {
				return invalid(file, join(apath, "run")+"["+pkgman.Strconv_Itoa(i)+"]",
					"\""+r+"\" is not a DB command (aliases may not run internal commands or other aliases)")
			}
		}
		if err := b.claim(name, "alias in "+file); err != nil {
			return err
		}
		b.db.aliases[name] = &Alias{Name: name, Help: a.Help, Usage: a.Usage, Group: group,
			Run: append([]string(nil), a.Run...), Hidden: a.Hidden, Deprecated: a.Deprecated}
		sec.Commands = append(sec.Commands, name)
	}
	b.db.sections[group] = sec
	return nil
}

// checkDeprecated makes sure every deprecated name points at a command or alias.
// For custom commands a bad target only skips that command.
func (b *builder) checkDeprecated(custom bool) *models.AppError {
	for _, name := range sorted(b.db.commands) {
		c := b.db.commands[name]
		if c == nil || c.Custom != custom || c.Deprecated == "" || b.targetExists(c.Deprecated, name) {
			continue
		}
		file := b.o.Files.Commands
		if custom {
			file = b.o.Files.CustomCommands
		}
		err := invalid(file, join(b.paths[name], "deprecated"),
			"\""+c.Deprecated+"\" is not a command or alias")
		if !custom {
			return err
		}
		b.skip(name, file, err)
		b.removeCommand(c)
	}
	if custom {
		return nil
	}
	for _, name := range sorted(b.db.aliases) {
		a := b.db.aliases[name]
		if a.Deprecated != "" && !b.targetExists(a.Deprecated, name) {
			return invalid(b.o.Files.Alias, "alias_cmds."+name+".deprecated",
				"\""+a.Deprecated+"\" is not a command or alias")
		}
	}
	return nil
}

func (b *builder) targetExists(target, self string) bool {
	return target != self && (b.db.commands[target] != nil || b.db.aliases[target] != nil)
}

// removeCommand takes a skipped custom command out of its section and parent.
func (b *builder) removeCommand(c *Command) {
	delete(b.db.commands, c.Name)
	delete(b.names, c.Name)
	sec := b.db.sections[c.Section]
	if sec == nil {
		return
	}
	sec.Commands = without(sec.Commands, c.Name)
	if sec.Parent != "" {
		p := b.db.commands[sec.Parent]
		p.Children = without(p.Children, c.Name)
		if len(p.Children) == 0 {
			delete(b.db.commands, p.Name)
			delete(b.names, p.Name)
			sec.Parent = ""
		}
	}
	if len(sec.Commands) == 0 {
		delete(b.db.sections, sec.Name)
	}
}

func without(list []string, name string) []string {
	out := list[:0]
	for _, v := range list {
		if v != name {
			out = append(out, v)
		}
	}
	return out
}

func (b *builder) anyOSElevate(c *Command) bool {
	for _, id := range c.OSIDs {
		if o := b.db.osByID[id]; o != nil && o.Elevate != nil && *o.Elevate {
			return true
		}
	}
	return false
}

// checkName checks a command, parent or alias name.
func (b *builder) checkName(name, path, file string) *models.AppError {
	if !isCommandName(name) {
		return invalid(file, path, "a name must be lowercase letters, digits and -, starting with a letter")
	}
	for _, w := range typeWords {
		if name == w || pkgman.Strings_HasPrefix(name, w+"-") {
			return invalid(file, path, "a name may not be or start with the response type \""+w+"\"")
		}
	}
	return nil
}

// fileProblem rejects a managed file, or skips a custom one with a warning.
func (b *builder) fileProblem(file string, custom bool, err *models.AppError) *models.AppError {
	if !custom {
		return err
	}
	b.skip("(whole file)", file, err)
	return nil
}

// dangerCheck runs the right danger check for where the text came from.
func dangerCheck(cmd, name, file string, custom bool) *models.AppError {
	check := tools.DangerCheck
	if custom {
		check = tools.DangerCheckCustom
	}
	err := check(cmd)
	if err == nil {
		return nil
	}
	e, _ := err.(*models.AppError)
	match, reason := "", ""
	if e != nil {
		match, reason = e.Args["match"], e.Args["reason"]
	}
	return models.NewAppError("dbman.danger_command", nil).
		With("name", name).With("file", file).With("match", match).With("reason", reason)
}

// EchoCommand is the command a parent_note becomes when it runs.
func EchoCommand(note string) string {
	return "echo '" + pkgman.Strings_ReplaceAll(note, "'", `'\''`) + "'"
}

func isSectionName(s string) bool {
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z') && !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '-' {
			return false
		}
	}
	return true
}

func isCommandName(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '-' {
			return false
		}
	}
	return true
}

func isOSID(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '_' {
			return false
		}
	}
	return true
}
