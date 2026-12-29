// Package boot gets the app ready before a command is parsed: paths, the
// user folder and its modes, the app conf, logging and first-run checks.
package boot

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
	"fetchhost/pkgs/core/userman"
)

// Options are the inputs main gives to Init.
type Options struct {
	Conf       []byte // the built-in fetchhost.conf
	AppVersion string // the app version from main
	DevRoot    string // folder of fh.go; used in a development run
	Release    bool   // a published build: it only runs installed

	// EnsureDB downloads the DB when its folder is missing. Nil only
	// reports a missing DB.
	EnsureDB func(env *Env) *models.AppError
}

// Development overrides for the DB repo, so a local signed test repo can be
// used. They are ignored by an installed copy.
const (
	devDBRepoEnv = "FH_DEV_DB_REPO" // file://<test repo>/.git
	devDBDirEnv  = "FH_DEV_DB_DIR"  // where its clone goes
)

// Development overrides for app updates: a fake install root to change and a
// local folder of signed test releases. They are ignored by an installed copy.
const (
	devInstallRootEnv = "FH_DEV_INSTALL_ROOT"
	devReleasesEnv    = "FH_DEV_RELEASES"
)

// Development overrides that add one public key (base64 ed25519) to the keys
// the app trusts, so test releases and test DBs can be signed with a local
// key. They are ignored by an installed copy.
const (
	devAppKeyEnv = "FH_DEV_APP_KEY"
	devDBKeyEnv  = "FH_DEV_DB_KEY"
)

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

	DBRepoURL     string // the official DB repo (or the development override)
	DBBranch      string
	CheckDBRecord bool             // check the signed record on load: always for an installed copy
	DBSetupErr    *models.AppError // the DB could not be downloaded at start

	AppKeys []string // public keys that may sign app releases
	DBKeys  []string // public keys that may sign the DB

	AppRoot     string // install root the app version commands change; "" in a development run
	ReleasesDir string // local test releases in place of GitHub (development only)

	UserDir      string
	KeysDir      string
	CustomDir    string
	StateDir     string
	LogsDir      string
	LogFile      string
	UserConfFile string
	CustomDBDir  string // where the user's own DB files are read from

	// The user's settings and accounts. AppConf is the built-in conf; Conf
	// has the user's settings applied over it.
	AppConf     models.Conf
	Users       userman.Store
	UserConf    *userman.UserConf
	UserConfErr error // user.conf could not be used; commands that need it report this

	NeedsSetup bool // no account yet
}

// Init runs the boot steps in order and returns the Env.
func Init(opts Options) (*Env, *models.AppError) {
	env := &Env{AppVersion: opts.AppVersion, Log: errman.Default()}

	// 1. Install root or development root.
	if err := findRoot(env, opts.DevRoot, opts.Release); err != nil {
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
	removeOldTemps(env)

	// 5. User config and first run.
	loadUserConf(env)

	// 6. Signing keys, DB folder and app updates.
	setKeys(env)
	checkDB(env, opts.EnsureDB)
	setAppUpdates(env)

	errman.Debug("boot done: root=" + env.RootDir + " db=" + env.DBDir + " user=" + env.UserDir)
	return env, nil
}

// loadUserConf reads user.conf and applies its settings. Settings the file
// did not have yet are written into it. A bad file is kept in UserConfErr,
// so help and version still work.
func loadUserConf(env *Env) {
	env.AppConf = env.Conf
	env.CustomDBDir = env.CustomDir
	env.Users = userman.Store{
		ConfFile: env.UserConfFile,
		KeysDir:  env.KeysDir,
		Conf:     env.AppConf,
		DirMode:  env.Modes.Dir,
		FileMode: env.Modes.File,
		KeyMode:  env.Modes.Key,
	}
	fileExists := exists(env.UserConfFile)
	uc, err := env.Users.Load()
	if err != nil {
		env.UserConfErr = err
		return
	}
	if text := env.Users.UnknownText(uc); text != "" {
		errman.Warn(text)
	}
	if fileExists && len(uc.Added) > 0 {
		if err := env.Users.Save(uc); err != nil {
			env.UserConfErr = err
			return
		}
		errman.Info("Added new settings to " + env.UserConfFile + ": " + pkgman.Strings_Join(uc.Added, ", "))
		uc.Added = nil
	}
	env.UserConf = uc
	env.NeedsSetup = len(uc.Accounts) == 0
	env.Conf = userman.Apply(env.AppConf, uc.Settings)
	if dir := uc.Settings.CustomDBDir; dir != "" {
		env.CustomDBDir = homeDir(dir)
	}
}

// homeDir turns a leading ~/ into the home folder.
func homeDir(path string) string {
	if path == "~" || pkgman.Strings_HasPrefix(path, "~/") {
		if home, err := pkgman.OS_UserHomeDir(); err == nil {
			return pkgman.Path_filepath_Join(home, path[1:])
		}
	}
	return pkgman.Path_filepath_Clean(path)
}

// tempAge is how old a leftover temporary file must be before it is removed,
// so a save running in another fetchhost at the same time is left alone.
const tempAge = 24 * pkgman.Time_Hour

// removeOldTemps deletes temporary files that a killed save left behind.
// A failure here only gets a warning.
func removeOldTemps(env *Env) {
	for _, dir := range []string{env.UserDir, env.KeysDir, env.StateDir} {
		removed, err := tools.RemoveOldTemps(dir, tempAge)
		for _, name := range removed {
			errman.Debug("removed leftover temporary file " + pkgman.Path_filepath_Join(dir, name))
		}
		if err != nil {
			errman.Warn("Could not remove leftover temporary files in " + dir)
		}
	}
}

// setKeys sets the trusted signing keys. Only a development run may add one.
func setKeys(env *Env) {
	env.AppKeys = withDevKey(tools.AppPublicKeys, devAppKeyEnv, env.Installed)
	env.DBKeys = withDevKey(tools.DBPublicKeys, devDBKeyEnv, env.Installed)
}

// withDevKey returns a copy of keys, plus the one in the variable name.
func withDevKey(keys []string, name string, installed bool) []string {
	out := append([]string(nil), keys...)
	key := pkgman.Strings_TrimSpace(pkgman.OS_Getenv(name))
	if installed || key == "" {
		return out
	}
	raw, err := pkgman.Encoding_base64_StdEncoding.DecodeString(key)
	if err != nil || len(raw) != pkgman.Crypto_ed25519_PublicKeySize {
		errman.Warn(name + " is not a public key (base64, 32 bytes), so it is not used")
		return out
	}
	errman.Debug("development signing key from " + name)
	return append(out, key)
}

// setDBRepo picks the DB repo and whether its signed record is checked. A
// development run may point at a local test repo; that repo is signed, so its
// record is checked too.
func setDBRepo(env *Env) {
	env.DBRepoURL = env.Conf.Updates.DB.RepoURL
	env.DBBranch = env.Conf.Updates.DB.Branch
	env.CheckDBRecord = env.Installed
	if env.Installed {
		return
	}
	if url := pkgman.OS_Getenv(devDBRepoEnv); url != "" {
		env.DBRepoURL = url
		env.CheckDBRecord = true
		errman.Debug("development DB repo " + url)
	}
	if dir := pkgman.OS_Getenv(devDBDirEnv); dir != "" && pkgman.Path_filepath_IsAbs(dir) {
		env.DBDir = pkgman.Path_filepath_Clean(dir)
	}
}

// setAppUpdates picks the install root the app version commands change. A
// development run has none, unless it points at a fake one for testing.
func setAppUpdates(env *Env) {
	if env.Installed {
		env.AppRoot = env.RootDir
		return
	}
	if dir := pkgman.OS_Getenv(devInstallRootEnv); dir != "" && pkgman.Path_filepath_IsAbs(dir) {
		env.AppRoot = pkgman.Path_filepath_Clean(dir)
		errman.Debug("development install root " + env.AppRoot)
	}
	if dir := pkgman.OS_Getenv(devReleasesEnv); dir != "" && pkgman.Path_filepath_IsAbs(dir) {
		env.ReleasesDir = pkgman.Path_filepath_Clean(dir)
		errman.Debug("development releases " + env.ReleasesDir)
	}
}

// checkDB downloads the DB when its folder is missing. A failed download does
// not stop the run: it is kept in DBSetupErr, and internal commands still work.
func checkDB(env *Env, ensure func(*Env) *models.AppError) {
	setDBRepo(env)
	if exists(env.DBDir) {
		env.DBReady = isClone(env.DBDir)
		return
	}
	if ensure == nil {
		errman.Warn("No database found at " + env.DBDir + ". Commands that need it will not work")
		return
	}
	env.DBSetupErr = ensure(env)
	env.DBReady = isClone(env.DBDir)
}

func isClone(dir string) bool {
	return exists(pkgman.Path_filepath_Join(dir, ".git"))
}

func exists(path string) bool {
	_, err := pkgman.OS_Lstat(path)
	return err == nil
}
