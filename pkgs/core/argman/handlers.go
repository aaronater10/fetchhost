package argman

import (
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/menuman"
	"fetchhost/pkgs/core/models"
)

// HandlerInput is what an internal command gets when it runs.
type HandlerInput struct {
	Value      string           // what was typed after the command
	DB         *dbman.DB        // nil when the DB could not be loaded
	DBError    *models.AppError // why the DB could not be loaded
	AppVersion string
}

// Handler runs an internal command and returns the text to print.
type Handler func(in HandlerInput) (string, *models.AppError)

// Commands without an entry here are names only for now.
var handlers = map[string]Handler{
	"help":    runHelp,
	"version": runVersion,
}

// Handler returns the code that runs the command, if it has any yet.
func (c InternalCmd) Handler() (Handler, bool) {
	h, ok := handlers[c.Name]
	return h, ok
}

func runHelp(in HandlerInput) (string, *models.AppError) {
	help := menuman.HelpInput{DB: in.DB, Arg: in.Value}
	if in.DB == nil && in.DBError != nil {
		help.DBError = errman.Text(in.DBError)
	}
	for _, c := range internalCmds {
		help.Internal = append(help.Internal, menuman.InternalEntry{Name: c.Name, Help: c.Help, IsFormat: c.DocOnly})
	}
	return menuman.Help(help)
}

// runVersion shows the DB version from fetchhost.fhdb when the DB loaded.
func runVersion(in HandlerInput) (string, *models.AppError) {
	db := ""
	if in.DB != nil {
		db = in.DB.Versions().Commands
	}
	return menuman.VersionText(in.AppVersion, db), nil
}
