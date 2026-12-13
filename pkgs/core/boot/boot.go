// Package boot gets the app ready before a command is parsed: paths, the
// user folder and its modes, the app conf, logging and first-run checks.
package boot

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
)

// Options are the inputs main gives to Init.
type Options struct {
	Conf       []byte // the built-in fetchhost.conf
	AppVersion string // build stamp; models.DevAppVersion when not stamped
	DevRoot    string // folder of fh.go; used in a development run

	// EnsureDB gets the DB folder ready (clones it if missing).
	// Nil until gitman exists: a missing DB is only reported.
	EnsureDB func(dbDir string) *models.AppError
}

// Modes are the file modes the user folder is kept at.
type Modes struct {
	Dir  pkgman.IO_fs_FileMode
	File pkgman.IO_fs_FileMode
	Key  pkgman.IO_fs_FileMode
}

// Env is everything later steps need to know about this run.
type Env struct {
	AppVersion string
	Conf       models.Conf
	Modes      Modes
	Log        *errman.Logger

	Installed bool   // true for an installed copy, false for a development run
	RootDir   string // install root, or the project folder in a development run
	DBDir     string
	DBReady   bool // the DB folder is a git clone

	UserDir      string
	KeysDir      string
	CustomDir    string
	StateDir     string
	LogsDir      string
	LogFile      string
	UserConfFile string
	CustomDBDir  string // where the user's own DB files are read from

	NeedsSetup bool // no user.conf yet
}

// Init runs the boot steps in order and returns the Env.
func Init(opts Options) (*Env, *models.AppError) {
	env := &Env{AppVersion: opts.AppVersion, Log: errman.Default()}

	// 1. Install root or development root.
	if err := findRoot(env, opts.DevRoot); err != nil {
		return nil, err
	}

	// 2. Built-in conf. Paths below are built from its names.
	conf, modes, err := parseConf(opts.Conf)
	if err != nil {
		return nil, err
	}
	env.Conf, env.Modes = conf, modes
	if pkgman.OS_Getenv(conf.Errman.DebugEnv) != "" {
		errman.SetDebug(true)
	}

	// 3. User folder: create, then keep its modes right.
	if err := setPaths(env); err != nil {
		return nil, err
	}
	created, err := makeDirs(env)
	if err != nil {
		return nil, err
	}
	if err := sweepModes(env); err != nil {
		return nil, err
	}

	// 4. Log file.
	if err := errman.AttachFile(env.LogFile, conf.Errman.LogRotationMaxMB, conf.Errman.LogRetention); err != nil {
		return nil, err
	}
	if created {
		errman.Info("Created user folder " + env.UserDir)
	}

	// 5. First run. Checking for accounts needs userman (later).
	env.NeedsSetup = !exists(env.UserConfFile)

	// 6. User config. Loading user.conf and custom_db_dir need userman (later).
	env.CustomDBDir = env.CustomDir

	// 7. DB folder.
	if err := checkDB(env, opts.EnsureDB); err != nil {
		return nil, err
	}

	errman.Debug("boot done: root=" + env.RootDir + " db=" + env.DBDir + " user=" + env.UserDir)
	return env, nil
}

// checkDB reports whether the DB folder is a git clone, and asks EnsureDB to
// fix it when it is not.
func checkDB(env *Env, ensure func(string) *models.AppError) *models.AppError {
	env.DBReady = isClone(env.DBDir)
	if env.DBReady {
		return nil
	}
	if ensure == nil {
		errman.Warn("No database found at " + env.DBDir + ". Commands that need it will not work")
		return nil
	}
	if err := ensure(env.DBDir); err != nil {
		return err
	}
	env.DBReady = isClone(env.DBDir)
	return nil
}

func isClone(dir string) bool {
	return exists(pkgman.Path_filepath_Join(dir, ".git"))
}

func exists(path string) bool {
	_, err := pkgman.OS_Lstat(path)
	return err == nil
}
