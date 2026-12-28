package argman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/menuman"
	"fetchhost/pkgs/core/models"
)

// earlyCommands are all a release build runs until it is installed. They need
// no user folder, DB or FH user.
var earlyCommands = map[string]bool{"install": true, "version": true, "help": true}

// Early picks a command that runs before anything is set up. That is always
// install and, for a release build that is not installed (notInstalled), also
// version and help; anything else is refused there. ok is false when the run
// goes on as normal.
func Early(args []string, notInstalled bool) (cmd InternalCmd, value string, ok bool, err *models.AppError) {
	if len(args) == 1 || len(args) == maxArgs {
		cmd, ok = FindInternal(NormalizeAction(args[0]))
		if len(args) == maxArgs {
			value = args[1]
		}
		ok = ok && earlyCommands[cmd.Name] && !pkgman.Strings_HasPrefix(value, "-")
	}
	switch {
	case ok && (notInstalled || cmd.Name == "install"):
		return cmd, value, true, nil
	case notInstalled:
		return InternalCmd{}, "", false, models.NewAppError("installman.install_first", nil)
	}
	return InternalCmd{}, "", false, nil
}

// runInstall shows the folder it will make, asks, then installs there.
func runInstall(in HandlerInput) (string, *models.AppError) {
	if in.Setup == nil {
		return "", models.NewAppError("errman.internal", nil)
	}
	folder, err := in.Setup.Folder(in.Value)
	if err != nil {
		return "", err
	}
	yes, aerr := in.Ask.AskYesNo(in.Ctx, "fetchhost "+in.AppVersion+" will be installed in this folder:\n  "+folder+"\nContinue? (y/n)")
	if aerr != nil {
		return "", askError(aerr, "argman.install_no_terminal")
	}
	if !yes {
		return "", nothingChanged()
	}
	if err := in.Setup.Install(in.Ctx, folder); err != nil {
		return "", err
	}
	return menuman.Installed(in.AppVersion, folder), nil
}
