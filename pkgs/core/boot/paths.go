package boot

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// Binary layout of an installed copy: <root>/app/<version>/fetchhost.
const (
	binaryName = "fetchhost"
	appDirName = "app"
	dbDirName  = "db"
)

// FindInstall returns the running program's path, with links resolved, and
// the install root when it is an installed copy ("" when it is not).
func FindInstall() (exe, root string, err error) {
	exe, err = pkgman.OS_Executable()
	if err == nil {
		exe, err = pkgman.Path_filepath_EvalSymlinks(exe)
	}
	if err != nil {
		return "", "", err
	}
	return exe, installRootOf(exe), nil
}

func installRootOf(exe string) string {
	appDir := pkgman.Path_filepath_Dir(pkgman.Path_filepath_Dir(exe))
	if pkgman.Path_filepath_Base(exe) != binaryName || pkgman.Path_filepath_Base(appDir) != appDirName {
		return ""
	}
	return pkgman.Path_filepath_Dir(appDir)
}

// findRoot decides if this is an installed copy or a development run, and
// sets the root folder. A release build is never a development run.
func findRoot(env *Env, devRoot string, release bool) *models.AppError {
	if _, root, err := FindInstall(); err == nil && root != "" {
		env.Installed = true
		env.RootDir = root
		return nil
	}
	if release {
		return models.NewAppError("installman.install_first", nil)
	}

	// Development run: the project folder holding fh.go.
	if devRoot == "" || !pkgman.Path_filepath_IsAbs(devRoot) {
		return models.NewAppError("boot.dev_root", nil)
	}
	env.RootDir = pkgman.Path_filepath_Clean(devRoot)
	return nil
}

// setPaths builds every path from the root, home and the conf names.
func setPaths(env *Env) *models.AppError {
	home, err := pkgman.OS_UserHomeDir()
	if err != nil {
		return models.NewAppError("boot.permissions", err).With("path", "home folder")
	}
	d, f := env.Conf.General.Dirs, env.Conf.General.Files

	env.UserDir = pkgman.Path_filepath_Join(home, d.UserDir)
	env.KeysDir = pkgman.Path_filepath_Join(env.UserDir, d.Keys)
	env.CustomDir = pkgman.Path_filepath_Join(env.UserDir, d.Custom)
	env.StateDir = pkgman.Path_filepath_Join(env.UserDir, d.State)
	env.LogsDir = pkgman.Path_filepath_Join(env.UserDir, d.Logs)
	env.LogFile = pkgman.Path_filepath_Join(env.LogsDir, f.Log)
	env.UserConfFile = pkgman.Path_filepath_Join(env.UserDir, f.UserConf)

	switch {
	case env.Installed:
		env.DBDir = pkgman.Path_filepath_Join(env.RootDir, dbDirName)
	case pkgman.Path_filepath_IsAbs(d.DBDir):
		env.DBDir = pkgman.Path_filepath_Clean(d.DBDir)
	default:
		env.DBDir = pkgman.Path_filepath_Join(env.RootDir, d.DBDir)
	}
	return nil
}
