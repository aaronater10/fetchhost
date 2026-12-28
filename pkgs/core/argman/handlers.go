package argman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/gitman"
	"fetchhost/pkgs/core/installman"
	"fetchhost/pkgs/core/menuman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/userman"
)

// HandlerInput is what an internal command gets when it runs.
type HandlerInput struct {
	Value      string           // what was typed after the command
	DB         *dbman.DB        // nil when the DB could not be loaded
	DBError    *models.AppError // why the DB could not be loaded
	AppVersion string

	Ctx      pkgman.Context_Context // ends on Ctrl-C
	Users    *userman.Manager
	UsersErr error // user.conf could not be used

	DBRepo *gitman.Manager // the DB commands; they do not need the DB to load

	// App version commands.
	Apps           *installman.Manager
	Setup          *installman.Setup                       // the first install
	DBRepoFor      func(appVersion string) *gitman.Manager // DB checks against another app version
	ConfirmUpdates bool                                    // ask app or DB before update and version-*
	KeepPrevious   int                                     // older versions kept after an upgrade
	Ask            models.Prompter
	Out            pkgman.IO_Writer // progress lines
}

// Handler runs an internal command and returns the text to print.
type Handler func(in HandlerInput) (string, *models.AppError)

// Commands without an entry here are names only for now.
var handlers = map[string]Handler{
	"help":    runHelp,
	"version": runVersion,
	"install": runInstall,

	"init":            users(func(in HandlerInput) (string, error) { return in.Users.Init(in.Ctx) }),
	"init-shortcut":   shortcut,
	"user-add":        users(func(in HandlerInput) (string, error) { return in.Users.Add(in.Ctx, in.Value) }),
	"user-update":     users(func(in HandlerInput) (string, error) { return in.Users.Update(in.Ctx, in.Value) }),
	"user-reset":      users(func(in HandlerInput) (string, error) { return in.Users.Reset(in.Ctx, in.Value) }),
	"user-remove":     users(func(in HandlerInput) (string, error) { return in.Users.Remove(in.Ctx, in.Value) }),
	"user-remove-all": users(func(in HandlerInput) (string, error) { return in.Users.RemoveAll(in.Ctx) }),
	"user-list":       users(func(in HandlerInput) (string, error) { return in.Users.List() }),
	"user-default":    users(func(in HandlerInput) (string, error) { return in.Users.SetDefault(in.Value) }),

	"update":           appCmd(moveUpdate),
	"version-latest":   appCmd(moveLatest),
	"version-rollback": appCmd(moveRollback),
	"version-switch":   appCmd(moveSwitch),
	"version-list":     runVersionList,

	"db-update":   dbCmd(func(in HandlerInput) (string, *models.AppError) { return in.DBRepo.Update(in.Ctx) }),
	"db-rollback": dbCmd(func(in HandlerInput) (string, *models.AppError) { return in.DBRepo.Rollback(in.Ctx) }),
	"db-switch":   dbCmd(func(in HandlerInput) (string, *models.AppError) { return in.DBRepo.Switch(in.Ctx, in.Value) }),
	"db-list":     dbCmd(func(in HandlerInput) (string, *models.AppError) { return in.DBRepo.List(in.Ctx) }),
	"db-version":  dbCmd(func(in HandlerInput) (string, *models.AppError) { return in.DBRepo.Version() }),
	"db-status":   dbCmd(func(in HandlerInput) (string, *models.AppError) { return in.DBRepo.StatusText(in.Ctx) }),
}

// dbCmd wraps a DB command. It needs no loaded DB, so it still works when
// the DB is missing or broken.
func dbCmd(run func(in HandlerInput) (string, *models.AppError)) Handler {
	return func(in HandlerInput) (string, *models.AppError) {
		if in.DBRepo == nil {
			return "", models.NewAppError("errman.internal", nil)
		}
		return run(in)
	}
}

// users wraps an account command: it needs a usable user.conf.
func users(run func(in HandlerInput) (string, error)) Handler {
	return func(in HandlerInput) (string, *models.AppError) {
		if in.UsersErr != nil {
			return "", asAppError(in.UsersErr)
		}
		text, err := run(in)
		if err != nil {
			return "", asAppError(err)
		}
		return text, nil
	}
}

// shortcut makes or checks the fh shortcut. It does not need user.conf, so it
// works even when that file has a problem.
func shortcut(in HandlerInput) (string, *models.AppError) {
	text, err := in.Users.Shortcut(in.Ctx)
	if err != nil {
		return "", asAppError(err)
	}
	return text, nil
}

func asAppError(err error) *models.AppError {
	var e *models.AppError
	if pkgman.Errors_As(err, &e) {
		return e
	}
	return models.NewAppError("errman.internal", err)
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
	text, err := menuman.Help(help)
	if err != nil && err.ID == "argman.cmd_not_exist" && in.DB == nil && in.DBError != nil {
		return "", in.DBError // the name may be in the DB that did not load
	}
	return text, err
}

// runVersion shows the DB version from fetchhost.fhdb when the DB loaded.
func runVersion(in HandlerInput) (string, *models.AppError) {
	db := ""
	if in.DB != nil {
		db = in.DB.Versions().Commands
	}
	return menuman.VersionText(in.AppVersion, db), nil
}
