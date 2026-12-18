package dbman

import "fetchhost/pkgs/core/models"

// Kind is what a name resolves to.
type Kind int

const (
	NotFound Kind = iota
	Internal
	AliasKind
	CommandKind
	SectionKind // only valid for help
)

func (k Kind) String() string {
	switch k {
	case Internal:
		return "internal"
	case AliasKind:
		return "alias"
	case CommandKind:
		return "command"
	case SectionKind:
		return "section"
	}
	return "not found"
}

// Command is a loaded command, with inherited values already applied.
// A section's parent is also a Command, with IsParent set.
type Command struct {
	Name       string
	Help       string
	Usage      string
	Section    string
	OSIDs      []string // ids for the active platform, in run order
	Available  bool     // has ids for the active platform
	Elevate    bool
	Sensitive  bool
	Hidden     bool
	Deprecated string
	InParent   bool
	ParentNote string
	ErrMatch   []string
	TimeoutSec int // 0 means the conf default
	IsParent   bool
	Children   []string // parent only: commands it runs, A to Z
	Custom     bool     // came from a custom DB file
}

// Alias is a loaded alias.
type Alias struct {
	Name       string
	Help       string
	Usage      string
	Group      string
	Run        []string
	Hidden     bool
	Deprecated string
}

// OSCmd is one OS command line.
type OSCmd struct {
	ID         string
	Cmd        string
	Header     string
	Elevate    *bool // nil means use the command's value
	TimeoutSec int
	Custom     bool // the text came from a custom DB file
}

// Section is a help section and its commands. An alias group is a Section
// too, with AliasGroup set and alias names in Commands.
type Section struct {
	Name       string
	Help       string
	Parent     string   // parent command name, or ""
	Commands   []string // A to Z
	Custom     bool
	AliasGroup bool
}

// Entry is the result of Resolve.
type Entry struct {
	Kind    Kind
	Name    string
	Command *Command
	Alias   *Alias
	Section *Section
}

// Versions holds the content version of each file that was loaded.
// Custom versions are empty when the custom file was not loaded.
type Versions struct {
	Commands, Alias, OS      string
	CustomCommands, CustomOS string
}

// DB is the loaded and indexed database.
type DB struct {
	Platform string
	Warnings []*models.AppError // custom entries and files that were skipped

	internal map[string]bool
	commands map[string]*Command
	aliases  map[string]*Alias
	sections map[string]*Section
	osByID   map[string]*OSCmd
	versions Versions
}

// Resolve looks a name up in the order internal, alias, command, then section.
func (db *DB) Resolve(name string) Entry {
	switch {
	case db.internal[name]:
		return Entry{Kind: Internal, Name: name}
	case db.aliases[name] != nil:
		return Entry{Kind: AliasKind, Name: name, Alias: db.aliases[name]}
	case db.commands[name] != nil:
		return Entry{Kind: CommandKind, Name: name, Command: db.commands[name]}
	case db.sections[name] != nil:
		return Entry{Kind: SectionKind, Name: name, Section: db.sections[name]}
	}
	return Entry{Kind: NotFound, Name: name}
}

// Expand returns the commands an entry runs: an alias runs its commands
// (a parent in it runs its children), a parent runs its children, and a
// command runs itself. Internal names and sections run nothing here.
func (db *DB) Expand(e Entry) []*Command {
	switch e.Kind {
	case AliasKind:
		var out []*Command
		for _, name := range e.Alias.Run {
			out = append(out, db.expandCommand(db.commands[name])...)
		}
		return out
	case CommandKind:
		return db.expandCommand(e.Command)
	}
	return nil
}

func (db *DB) expandCommand(c *Command) []*Command {
	if c == nil {
		return nil
	}
	if !c.IsParent {
		return []*Command{c}
	}
	out := make([]*Command, 0, len(c.Children))
	for _, name := range c.Children {
		out = append(out, db.commands[name])
	}
	return out
}

// OSCommand returns an OS command by id.
func (db *DB) OSCommand(id string) (*OSCmd, bool) {
	o, ok := db.osByID[id]
	return o, ok
}

// Versions returns the content versions of the loaded files.
func (db *DB) Versions() Versions {
	return db.versions
}
