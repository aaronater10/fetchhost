package argman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/gitman"
	"fetchhost/pkgs/core/installman"
	"fetchhost/pkgs/core/models"
)

// appMove is an app version command that changes the app.
type appMove struct {
	name   string      // the command
	prune  bool        // clean up old versions afterwards
	dbMove gitman.Move // the matching DB command
	verb   string      // "update", "roll back", "switch"
}

var (
	moveUpdate   = appMove{"update", true, gitman.MoveUpdate, "update"}
	moveRollback = appMove{"version-rollback", false, gitman.MoveRollback, "roll back"}
	moveSwitch   = appMove{"version-switch", false, gitman.MoveSwitch, "switch"}
)

func appCmd(mv appMove) Handler {
	return func(in HandlerInput) (string, *models.AppError) {
		if in.Apps == nil || in.DBRepo == nil || in.DBRepoFor == nil || in.Ask == nil {
			return "", models.NewAppError("errman.internal", nil)
		}
		askIfBadConf(&in)
		return runAppMove(in, mv)
	}
}

// askIfBadConf makes a command ask when user.conf cannot be used, as
// confirm_updates is unknown then. A bad user.conf must not block the way to
// a version that can read it.
func askIfBadConf(in *HandlerInput) {
	if in.UsersErr == nil {
		return
	}
	say(in.Out, errman.Text(asAppError(in.UsersErr)),
		"Your settings could not be used, so this command asks before it changes anything.", "")
	in.ConfirmUpdates = true
}

func runVersionList(in HandlerInput) (string, *models.AppError) {
	if in.Apps == nil {
		return "", models.NewAppError("errman.internal", nil)
	}
	return in.Apps.List(in.Ctx)
}

// runVersionRemove deletes one installed version that is not in use.
func runVersionRemove(in HandlerInput) (string, *models.AppError) {
	if in.Apps == nil || in.Ask == nil {
		return "", models.NewAppError("errman.internal", nil)
	}
	v := installman.Normalize(in.Value)
	if err := in.Apps.CanRemove(v); err != nil {
		return "", err
	}
	askIfBadConf(&in)
	if in.ConfirmUpdates {
		yes, aerr := in.Ask.AskYesNo(in.Ctx, "Remove fetchhost "+v+"? While it is available, \"fh version-switch "+v+"\" gets it back. (y/n)")
		if aerr != nil {
			return "", askError(aerr, "argman.confirm_no_terminal")
		}
		if !yes {
			return "", nothingChanged()
		}
	}
	if err := in.Apps.Remove(v); err != nil {
		return "", err
	}
	return "Removed fetchhost " + v + ".", nil
}

// askCleanup asks if the old versions may be removed. Enter means yes, and an
// unclear answer keeps them.
func askCleanup(in HandlerInput, old []string) (bool, *models.AppError) {
	answer, err := in.Ask.AskLine(in.Ctx, "Cleanup will remove older versions: "+pkgman.Strings_Join(old, ", ")+
		"\nTo get one back, run \"fh version-switch <version>\".\nRemove them? (Y/n)")
	if err != nil {
		return false, askError(err, "argman.confirm_no_terminal")
	}
	switch pkgman.Strings_ToLower(answer) {
	case "", "y", "yes":
		return true, nil
	}
	return false, nil
}

// cleanup removes the old versions and says what was done.
func cleanup(apps *installman.Manager, old []string) []string {
	var lines, removed []string
	for _, v := range old {
		if err := apps.Remove(v); err != nil {
			lines = append(lines, "Could not remove every old version: "+errman.Text(err))
			break
		}
		removed = append(removed, v)
	}
	if len(removed) > 0 {
		lines = append([]string{"Removed old versions: " + pkgman.Strings_Join(removed, ", ") + "."}, lines...)
	}
	return lines
}

// runAppMove works out the target version, asks app, DB, both or nothing,
// then does that. Nothing changes until every check has passed.
func runAppMove(in HandlerInput, mv appMove) (string, *models.AppError) {
	apps := in.Apps
	if err := apps.Ready(); err != nil {
		return "", err
	}
	from := apps.Current()

	var to string
	var err *models.AppError
	switch mv.name {
	case "update":
		to, err = apps.Newest(in.Ctx)
	case "version-rollback":
		to, err = apps.Previous(in.Ctx)
	default:
		to, err = apps.Find(in.Ctx, in.Value)
	}
	if err != nil {
		return "", err
	}
	if mv.prune {
		switch c := compareVersions(to, from); {
		case c == 0:
			return "Already on the newest version (" + to + ").", nil
		case c < 0:
			return "The newest release (" + to + ") is older than this version (" + from + "). Nothing was changed.", nil
		}
	}
	if to == from {
		return "The app is already at version " + to + ".", nil
	}

	dbSpec := ""
	if mv.dbMove == gitman.MoveSwitch {
		dbSpec = "v" + to
	}
	choice := "a"
	if in.ConfirmUpdates {
		answer, aerr := in.Ask.AskLine(in.Ctx, question(mv, from, to, dbSpec))
		if aerr != nil {
			return "", askError(aerr, "argman.confirm_no_terminal")
		}
		choice = pkgman.Strings_ToLower(answer)
	}

	switch choice {
	case "d":
		return runDBMove(in, in.DBRepo, mv.dbMove, dbSpec)
	case "a", "b":
	default:
		return "", nothingChanged()
	}

	both := choice == "b"
	target := in.DBRepoFor(to)
	if both {
		if _, cerr := target.Check(in.Ctx, mv.dbMove, dbSpec); cerr != nil {
			return "", models.NewAppError("argman.both_refused", nil).With("reason", errman.Text(cerr))
		}
	}

	var old []string
	clean := true
	if mv.prune {
		if old, err = apps.Prunable(to, in.KeepPrevious); err != nil {
			return "", err
		}
		if len(old) > 0 && in.ConfirmUpdates {
			if clean, err = askCleanup(in, old); err != nil {
				return "", err
			}
		}
	}

	crossed, complete, berr := apps.Crossed(in.Ctx, from, to)
	if berr != nil {
		return "", berr
	}
	if !complete {
		say(in.Out, "The list of releases could not be read, so only installed versions were checked for breaking changes.")
	}
	if len(crossed) > 0 {
		prompt := breakingQuestion(crossed, from, to)
		yes, aerr := in.Ask.AskYesNo(in.Ctx, prompt)
		if aerr != nil {
			return "", askError(aerr, "argman.breaking_no_terminal")
		}
		if !yes {
			return "", nothingChanged()
		}
	}

	if err := apps.Install(in.Ctx, to); err != nil {
		return "", err
	}
	if err := apps.Activate(in.Ctx, to); err != nil {
		return "", err
	}
	lines := []string{"Switched the app from " + from + " to " + to + "."}
	switch {
	case len(old) == 0:
	case clean:
		lines = append(lines, cleanup(apps, old)...)
	default:
		lines = append(lines, "Kept old versions: "+pkgman.Strings_Join(old, ", ")+".")
	}

	if !both {
		return pkgman.Strings_Join(append(lines, target.CompatText()), "\n"), nil
	}
	say(in.Out, lines...)
	dbFrom := target.Current()
	text, derr := runDBMove(in, target, mv.dbMove, dbSpec)
	reason := ""
	switch {
	case derr != nil:
		reason = errman.Text(derr)
	case text == gitman.KeptText:
		reason = "you chose not to change it"
	}
	if reason != "" {
		return "", models.NewAppError("argman.both_db_failed", nil).
			With("app", to).With("db", dbFrom).With("reason", reason)
	}
	return text, nil
}

// question is the app-or-DB question, asked once the target is known.
func question(mv appMove, from, to, dbSpec string) string {
	dbCmd := map[gitman.Move]string{
		gitman.MoveUpdate: "fh db-update", gitman.MoveRollback: "fh db-rollback", gitman.MoveSwitch: "fh db-switch " + dbSpec,
	}[mv.dbMove]
	return pkgman.Strings_Join([]string{
		"This can " + mv.verb + " the fetchhost app from " + from + " to " + to + ", the DB, or both.",
		"What do you want to " + mv.verb + "?",
		"  a) the app, to " + to,
		"  d) the DB only (same as \"" + dbCmd + "\")",
		"  b) both: the app to " + to + ", then the DB (same as \"" + dbCmd + "\")",
		"  n) nothing, cancel",
		"Choose (a/d/b/n):",
	}, "\n")
}

// breakingQuestion names the breaking versions a move passes.
func breakingQuestion(crossed []installman.CrossedVersion, from, to string) string {
	if len(crossed) == 1 && crossed[0].Version == to {
		info := crossed[0].Info
		switch {
		case info.Unknown:
			return "Version " + to + " may be a breaking move (its saved breaking information could not be read). Continue? (y/n)"
		case info.Note != "":
			return "What breaks: " + info.Note + "\nVersion " + to + " is marked as a breaking move. Continue? (y/n)"
		}
		return "Version " + to + " is marked as a breaking move. Continue? (y/n)"
	}
	lines := []string{"This move passes:"}
	if compareVersions(to, from) < 0 {
		lines[0] = "Going back to " + to + " undoes:"
	}
	for _, c := range crossed {
		line := "  " + c.Version + ", breaking"
		if c.Info.Unknown {
			line = "  " + c.Version + ", may be breaking (it could not be checked)"
		} else if c.Info.Note != "" {
			line += ": " + c.Info.Note
		}
		lines = append(lines, line)
	}
	return pkgman.Strings_Join(append(lines, "Continue? (y/n)"), "\n")
}

// runDBMove runs a DB command exactly as it works on its own.
func runDBMove(in HandlerInput, m *gitman.Manager, move gitman.Move, spec string) (string, *models.AppError) {
	switch move {
	case gitman.MoveRollback:
		return m.Rollback(in.Ctx)
	case gitman.MoveSwitch:
		return m.Switch(in.Ctx, spec)
	}
	return m.Update(in.Ctx)
}

// askError turns a failed question into the error to show. No terminal gets
// its own message; Ctrl-C and others pass through.
func askError(err error, noTerminalID string) *models.AppError {
	var e *models.AppError
	if pkgman.Errors_As(err, &e) && e.ID == "tools.no_terminal" {
		return models.NewAppError(noTerminalID, nil)
	}
	return asAppError(err)
}

func nothingChanged() *models.AppError {
	return models.NewAppError("argman.nothing_changed", nil)
}

// PlainErrors are shown as they are, without the error prefix. They still
// end the run with an error code.
var PlainErrors = map[string]bool{
	"argman.nothing_changed":      true,
	"argman.confirm_no_terminal":  true,
	"argman.breaking_no_terminal": true,
	"argman.install_no_terminal":  true,
}

func say(out pkgman.IO_Writer, lines ...string) {
	if out == nil {
		return
	}
	for _, l := range lines {
		pkgman.Fmt_Fprintln(out, l)
	}
}

func compareVersions(a, b string) int {
	return pkgman.Semver_Compare("v"+a, "v"+b)
}
