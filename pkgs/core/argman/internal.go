// Package argman turns the command line into targets and a run plan.
package argman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// ArgRule says whether an internal command takes a value.
type ArgRule int

const (
	ArgNone ArgRule = iota
	ArgOptional
	ArgRequired
)

// Help groups for internal commands.
const (
	GroupInternal = "Internal"
	GroupUser     = "User"
	GroupDatabase = "Database"
	GroupFormats  = "Formats"
)

// InternalCmd is a command built into the app.
type InternalCmd struct {
	Name    string
	Group   string
	Help    string
	Args    ArgRule
	DocOnly bool // only explained in help, never run
	NeedsDB bool // false lets it run when the DB is missing or broken
}

var internalCmds = []InternalCmd{
	{Name: "help", Group: GroupInternal, Args: ArgOptional, NeedsDB: true,
		Help: "Show help for sections, commands, or \"all\""},
	{Name: "version", Group: GroupInternal, Help: "Show the app and database versions"},
	{Name: "update", Group: GroupInternal, Help: "Update the app to the newest release"},
	{Name: "version-list", Group: GroupInternal, Help: "List installed and available app versions"},
	{Name: "version-latest", Group: GroupInternal, Help: "Switch to the newest app version"},
	{Name: "version-rollback", Group: GroupInternal, Help: "Switch to the previous app version"},
	{Name: "version-switch", Group: GroupInternal, Args: ArgRequired, Help: "Switch to a given app version"},
	{Name: "init", Group: GroupInternal, Help: "Run the first-time setup"},

	{Name: "user-add", Group: GroupUser, Args: ArgRequired, Help: "Add an account"},
	{Name: "user-update", Group: GroupUser, Args: ArgOptional,
		Help: "Update an account (the default account if no name is given)"},
	{Name: "user-reset", Group: GroupUser, Args: ArgOptional,
		Help: "Reset an account's key and secrets (the default account if no name is given)"},
	{Name: "user-remove", Group: GroupUser, Args: ArgRequired, Help: "Remove an account"},
	{Name: "user-list", Group: GroupUser, Help: "List accounts"},
	{Name: "user-default", Group: GroupUser, Args: ArgRequired, Help: "Set the default account"},

	{Name: "db-version", Group: GroupDatabase, Help: "Show the database version"},
	{Name: "db-update", Group: GroupDatabase, Help: "Update the database to the newest version"},
	{Name: "db-rollback", Group: GroupDatabase, Help: "Move the database back one version"},
	{Name: "db-status", Group: GroupDatabase, Help: "Show the state of the database"},
	{Name: "db-list", Group: GroupDatabase, Help: "List database releases"},
	{Name: "db-switch", Group: GroupDatabase, Args: ArgRequired,
		Help: "Switch the database to a release tag or commit"},

	{Name: "raw", Group: GroupFormats, DocOnly: true, Help: "Output text only, without headers (raw=<command>)"},
	{Name: "json", Group: GroupFormats, DocOnly: true, Help: "Output as JSON (json=<command>)"},
	{Name: "yaml", Group: GroupFormats, DocOnly: true, Help: "Output as YAML (yaml=<command>)"},
	{Name: "csv", Group: GroupFormats, DocOnly: true, Help: "Output as CSV (csv=<command>)"},
}

// reservedOnly are names kept for later. They are not commands yet.
var reservedOnly = []string{"toml", "xml"}

// InternalCommands returns every internal command.
func InternalCommands() []InternalCmd {
	return append([]InternalCmd(nil), internalCmds...)
}

// ReservedNames returns the names no DB command or alias may use.
func ReservedNames() []string {
	names := make([]string, 0, len(internalCmds)+len(reservedOnly))
	for _, c := range internalCmds {
		names = append(names, c.Name)
	}
	return append(names, reservedOnly...)
}

// FindInternal looks up an internal command by name.
func FindInternal(name string) (InternalCmd, bool) {
	for _, c := range internalCmds {
		if c.Name == name {
			return c, true
		}
	}
	return InternalCmd{}, false
}

// CheckArg checks the value typed after an internal command.
func (c InternalCmd) CheckArg(value string) *models.AppError {
	empty := pkgman.Strings_TrimSpace(value) == ""
	switch {
	case c.DocOnly, c.Args == ArgNone && !empty:
		return models.NewAppError("argman.cannot_use_internal", nil).With("item", c.Name)
	case c.Args == ArgRequired && empty:
		return models.NewAppError("argman.arg_missing", nil).With("item", c.Name)
	}
	return nil
}
