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

// findRoot decides if this is an installed copy or a development run, and
// sets the root folder.
func findRoot(env *Env, devRoot string) *models.AppError {
	exe, err := pkgman.OS_Executable()
	if err == nil {
		exe, err = pkgman.Path_filepath_EvalSymlinks(exe)
	}
	if err == nil && pkgman.Path_filepath_Base(exe) == binaryName {
		versionDir := pkgman.Path_filepath_Dir(exe)
		appDir := pkgman.Path_filepath_Dir(versionDir)
		if pkgman.Path_filepath_Base(appDir) == appDirName {
			env.Installed = true
			env.RootDir = pkgman.Path_filepath_Dir(appDir)
			return nil
		}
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
