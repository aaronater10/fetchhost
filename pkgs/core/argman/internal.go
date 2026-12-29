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

// InternalCmd is a command built into the app.
type InternalCmd struct {
	Name    string
	Help    string
	Args    ArgRule
	DocOnly bool // only explained in help, never run
	NeedsDB bool // false lets it run when the DB is missing or broken
}

var internalCmds = []InternalCmd{
	{Name: "help", Args: ArgOptional, NeedsDB: true,
		Help: "Show help for sections, commands, or \"all\""},
	{Name: "version", Help: "Show the app and database versions"},
	{Name: "install", Args: ArgOptional,
		Help: "Install a downloaded release into a new folder (default ./fh_client)"},
	{Name: "update", Help: "Update the app to the newest release"},
	{Name: "version-list", Help: "List installed and available app versions"},
	{Name: "version-rollback", Help: "Switch to the previous app version"},
	{Name: "version-switch", Args: ArgRequired, Help: "Switch to a given app version"},
	{Name: "version-remove", Args: ArgRequired, Help: "Remove an installed app version"},
	{Name: "init", Help: "Run first-time setup"},
	{Name: "init-shortcut", Help: "Add or verify the \"fh\" command shortcut"},

	{Name: "user-add", Args: ArgRequired, Help: "Add an FH user (tied to one SSH account)"},
	{Name: "user-update", Args: ArgOptional,
		Help: "Update an FH user (default is used if no name given)"},
	{Name: "user-reset", Args: ArgOptional,
		Help: "Reset an FH user with new key and secrets (default is used if no name given)"},
	{Name: "user-remove", Args: ArgRequired, Help: "Remove an FH user (only from fetchhost, not the servers)"},
	{Name: "user-remove-all", Help: "Remove all FH users (only from fetchhost, not the servers)"},
	{Name: "user-list", Help: "List FH users and their SSH accounts"},
	{Name: "user-default", Args: ArgRequired, Help: "Set the default FH user"},

	{Name: "db-version", Help: "Show the database version"},
	{Name: "db-update", Help: "Update the database to the newest version"},
	{Name: "db-rollback", Help: "Move the database back one version"},
	{Name: "db-status", Help: "Show the state of the database"},
	{Name: "db-list", Help: "List database releases"},
	{Name: "db-switch", Args: ArgRequired,
		Help: "Switch the database to a release tag or commit"},

	{Name: "raw", DocOnly: true, Help: "Output text only, without headers (raw=<command>)"},
	{Name: "json", DocOnly: true, Help: "Output as JSON (json=<command>)"},
	{Name: "yaml", DocOnly: true, Help: "Output as YAML (yaml=<command>)"},
	{Name: "csv", DocOnly: true, Help: "Output as CSV (csv=<command>)"},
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
