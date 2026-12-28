package main

/*
Fetchhost - easily and securely fetch data from systems over SSH
*/

// Imports
import (
	_ "embed"

	"fetchhost/pkgs"
	"fetchhost/pkgs/core/argman"
	"fetchhost/pkgs/core/boot"
	"fetchhost/pkgs/core/conman"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/gitman"
	"fetchhost/pkgs/core/installman"
	"fetchhost/pkgs/core/jobman"
	"fetchhost/pkgs/core/menuman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/noticeman"
	"fetchhost/pkgs/core/tools"
	"fetchhost/pkgs/core/userman"
)

// version is the app version. A release build can set it with
// -ldflags "-X main.version=1.2.3".
var version = "0.1.0"

// release marks a published build. The release pipeline sets it with
// -ldflags "-X main.release=true"; a plain go run or go build leaves it empty.
var release = ""

//go:embed conf/fetchhost.conf
var embeddedConf []byte

func main() {
	pkgman.OS_Exit(run())
}

// run does the whole run and returns the exit code.
func run() int {
	// The install check of a new version runs only this, before anything else.
	if len(pkgman.OS_Args) == 2 && pkgman.OS_Args[1] == "version" && pkgman.OS_Getenv(installman.VersionCheckEnv) == "1" {
		pkgman.Fmt_Println("fetchhost: " + version)
		return models.ExitOK
	}
	defer errman.Close()

	// Installing needs no setup, and it is all a release build can do (with
	// version and help) until it is installed.
	exe, root, ferr := boot.FindInstall()
	cmd, value, early, err := argman.Early(pkgman.OS_Args[1:], release != "" && root == "")
	if err != nil {
		return errman.Report(err)
	}
	if early {
		if ferr != nil {
			return errman.Report(models.NewAppError("errman.internal", ferr))
		}
		return runEarly(cmd, value, &installman.Setup{Exe: exe, Version: version, Installed: root != ""})
	}

	env, err := boot.Init(boot.Options{
		Conf:       embeddedConf,
		AppVersion: version,
		DevRoot:    sourceDir(),
		Release:    release != "",
		EnsureDB: func(env *boot.Env) *models.AppError {
			return dbManager(env, env.AppVersion).Install(pkgman.Context_Background())
		},
	})
	if err != nil {
		return errman.Report(err)
	}

	updates := updateChecker(env)

	raw, err := argman.Collect(pkgman.OS_Args[1:], pkgman.OS_Stdin)
	if err != nil {
		if err.ID == "argman.usage" {
			if env.NeedsSetup {
				pkgman.Fmt_Fprintln(pkgman.OS_Stderr, menuman.NoFHUsers()+"\n")
			}
			pkgman.Fmt_Fprintln(pkgman.OS_Stderr, errman.Text(err)) // as it is, without the error prefix
			updates.Daily(pkgman.Context_Background())
			if len(pkgman.OS_Args) == 1 {
				showUpdates(updates, pkgman.OS_Stderr)
			}
			return models.ExitError
		}
		return errman.Report(err)
	}
	action, err := argman.ParseAction(raw.Action)
	if err != nil {
		return errman.Report(err)
	}

	// From here Ctrl-C stops the run cleanly. Before this it just ends the app,
	// so reading stdin can always be stopped.
	ctx, stop := untilStopped()
	defer stop()

	users := &userman.Manager{
		Store:      env.Users,
		StateDir:   env.StateDir,
		Ask:        tools.Terminal{},
		Out:        pkgman.OS_Stderr,
		AppVersion: env.AppVersion,
	}
	if env.Installed {
		users.LinkTarget = installman.CurrentProgram(env.RootDir)
	}
	if cmd, ok := argman.SingleInternal(action); ok {
		// The check comes after the command, as both may change the DB folder.
		code := runInternal(ctx, env, users, cmd, raw.TargetArg)
		updates.Daily(ctx)
		if cmd.Name == "help" && code == models.ExitOK && (raw.TargetArg == "" || raw.TargetArg == "all") {
			showUpdates(updates, pkgman.OS_Stdout)
		}
		return code
	}
	// A run on hosts only reads the DB files, so the check runs beside it.
	checked := make(chan struct{})
	go func() {
		defer close(checked)
		updates.Daily(ctx)
	}()
	code := runOnHosts(ctx, env, users, raw, action)
	<-checked
	return code
}

// showUpdates prints the banner for new versions below the help text.
func showUpdates(updates *noticeman.Checker, out *pkgman.OS_File) {
	if text := menuman.Updates(updates.Updates()); text != "" {
		pkgman.Fmt_Fprintln(out, "\n"+text)
	}
}

// untilStopped gives a context that ends on Ctrl-C.
func untilStopped() (pkgman.Context_Context, pkgman.Context_CancelFunc) {
	return pkgman.OS_signal_NotifyContext(pkgman.Context_Background(), pkgman.Syscall_SIGINT, pkgman.Syscall_SIGTERM)
}

// runEarly runs install, version or help without the user folder or the DB.
func runEarly(cmd argman.InternalCmd, value string, setup *installman.Setup) int {
	if err := cmd.CheckArg(value); err != nil {
		return errman.Report(err)
	}
	handler, ok := cmd.Handler()
	if !ok {
		return errman.Report(models.NewAppError("argman.not_ready", nil).With("item", cmd.Name))
	}
	ctx, stop := untilStopped()
	defer stop()
	text, err := handler(argman.HandlerInput{
		Value: value, DBError: models.NewAppError("installman.install_first", nil), AppVersion: version,
		Ctx: ctx, Setup: setup, Ask: tools.Terminal{}, Out: pkgman.OS_Stderr,
	})
	if err != nil {
		return handlerError(ctx, err)
	}
	return printSegments([]models.OutputSegment{{Text: text + "\n", Stream: models.StreamStdout}})
}

// handlerError shows why an internal command failed.
func handlerError(ctx pkgman.Context_Context, err *models.AppError) int {
	if ctx.Err() != nil {
		return interrupted()
	}
	if argman.PlainErrors[err.ID] {
		pkgman.Fmt_Fprintln(pkgman.OS_Stderr, errman.Text(err))
		return models.ExitError
	}
	return errman.Report(err)
}

// runInternal runs a command built into the app. A DB that does not load is
// not an error here: the command gets the reason and decides.
func runInternal(ctx pkgman.Context_Context, env *boot.Env, users *userman.Manager, cmd argman.InternalCmd, value string) int {
	if err := cmd.CheckArg(value); err != nil {
		return errman.Report(err)
	}
	handler, ok := cmd.Handler()
	if !ok {
		return errman.Report(models.NewAppError("argman.not_ready", nil).With("item", cmd.Name))
	}
	// A DB that could not be downloaded at start is reported once. db-update
	// tries again and reports for itself.
	if env.DBSetupErr != nil && cmd.Name != "db-update" {
		errman.Report(env.DBSetupErr)
	}
	db, dbErr := loadDB(env)
	text, err := handler(argman.HandlerInput{
		Value: value, DB: db, DBError: dbErr, AppVersion: env.AppVersion,
		Ctx: ctx, Users: users, UsersErr: env.UserConfErr,
		DBRepo:         dbManager(env, env.AppVersion),
		Apps:           appManager(env),
		DBRepoFor:      func(v string) *gitman.Manager { return dbManager(env, v) },
		ConfirmUpdates: env.Conf.User.ConfirmUpdates,
		KeepPrevious:   env.Conf.Updates.KeepPrevious,
		Ask:            tools.Terminal{},
		Out:            pkgman.OS_Stderr,
	})
	if err != nil {
		return handlerError(ctx, err)
	}
	if cmd.Name == "help" && env.NeedsSetup {
		text = menuman.NoFHUsers() + "\n\n" + text
	}
	return printSegments([]models.OutputSegment{{Text: text + "\n", Stream: models.StreamStdout}})
}

// runOnHosts runs DB commands on every target and prints the results.
func runOnHosts(ctx pkgman.Context_Context, env *boot.Env, users *userman.Manager, raw argman.RawArgs, action models.ParsedAction) int {
	// The user's settings shape the whole run, so a bad one stops it here.
	if env.UserConfErr != nil {
		return errman.Report(env.UserConfErr)
	}
	db, err := loadDB(env)
	if err != nil {
		return errman.Report(err)
	}
	items, err := argman.Resolve(db, action)
	if err != nil {
		return errman.Report(err)
	}
	if err := argman.RequireTarget(raw, action); err != nil {
		return errman.Report(err)
	}
	targets, err := argman.ParseTargets(raw.TargetArg, env.Conf.Argman.MaxTargets)
	if err != nil {
		return errman.Report(err)
	}
	plan, err := argman.BuildPlan(db, raw.Action, items)
	if err != nil {
		return errman.Report(err)
	}

	if plan.Sensitive && env.Conf.User.ConfirmSensitive {
		yes, err := tools.Terminal{}.AskYesNo(ctx, menuman.ConfirmSensitive())
		switch {
		case ctx.Err() != nil:
			return interrupted()
		case err != nil:
			return errman.Report(err)
		case !yes:
			pkgman.Fmt_Fprintln(pkgman.OS_Stderr, "Did not proceed")
			return models.ExitOK
		}
	}

	isMulti := len(targets) > 1
	fake := conman.FakeRunner{Tests: env.Conf.Tests, Conf: env.Conf.Conman}
	real := conman.NewSSHRunner(env.Conf.Conman)
	if env.Conf.Conman.HostKeyPolicy == models.HostKeyAcceptAll {
		errman.Warn("Host keys are not checked in this run (host key policy \"accept-all\")")
	}

	res, code := signIn(ctx, env, users, real, fake, targets)
	if res == nil {
		return code
	}
	results := runJobs(ctx, env.Conf, plan, targets, res, real, fake, isMulti)
	res.Wipe()
	if ctx.Err() != nil {
		return interrupted()
	}

	segments, code, err := tools.ProcessOutput(plan, results, isMulti, env.Conf.Output)
	if err != nil {
		return errman.Report(err)
	}
	if printed := printSegments(segments); printed != models.ExitOK {
		return printed
	}
	return code
}

// signIn gets the sign-in of every real host's account and checks the logins
// that are due. Test hosts need no account. With no account yet, the setup
// runs first. A nil result means stop, with the exit code given.
func signIn(ctx pkgman.Context_Context, env *boot.Env, users *userman.Manager, real *conman.SSHRunner, fake conman.FakeRunner, targets []models.Target) (*userman.Resolved, int) {
	var hosts []models.Target
	for _, t := range targets {
		if !fake.Has(t.Host) {
			hosts = append(hosts, t)
		}
	}
	if len(hosts) == 0 {
		return &userman.Resolved{}, models.ExitOK
	}

	uc := env.UserConf
	if env.NeedsSetup {
		pkgman.Fmt_Fprintln(pkgman.OS_Stderr, "No FH user is set up yet, so setup runs first.")
		text, err := users.Init(ctx)
		if ctx.Err() != nil {
			return nil, interrupted()
		}
		if err != nil {
			return nil, errman.Report(err)
		}
		pkgman.Fmt_Fprintln(pkgman.OS_Stderr, text)
		if uc, err = env.Users.Load(); err != nil {
			return nil, errman.Report(err)
		}
		if len(uc.Accounts) == 0 {
			return nil, errman.Report(models.NewAppError("userman.no_accounts", nil))
		}
	}

	res, err := users.Resolve(ctx, uc, hosts)
	if ctx.Err() != nil {
		return nil, interrupted()
	}
	if err != nil {
		return nil, errman.Report(err)
	}
	err = users.VerifyLogins(ctx, res, hosts, func(ctx pkgman.Context_Context, creds models.Credentials, host models.Target) models.HostStatus {
		return real.Run(ctx, host, creds, verifyPlan).Status
	})
	if ctx.Err() != nil {
		res.Wipe()
		return nil, interrupted()
	}
	if err != nil {
		res.Wipe()
		return nil, errman.Report(err)
	}
	return res, models.ExitOK
}

// verifyPlan is what a login check runs: a harmless command.
var verifyPlan = models.Plan{Items: []models.RunItem{{
	UserCmd: "hostname", RootCmd: "hostname", Command: "hostname", Header: "Hostname",
}}}

// runJobs runs the plan on every target, some at a time. A host that could
// not run is reported as soon as it fails.
func runJobs(ctx pkgman.Context_Context, conf models.Conf, plan models.Plan, targets []models.Target, res *userman.Resolved, real *conman.SSHRunner, fake conman.FakeRunner, isMulti bool) []models.HostResult {

	report := func(r models.HostResult) models.HostResult {
		if r.Err != nil {
			errman.HostError(r.Target, isMulti, r.Err)
		}
		return r
	}
	return jobman.Run(ctx, targets, conf.Jobman.MaxJobsAtTime, jobman.Job[models.Target, models.HostResult]{
		Do: func(ctx pkgman.Context_Context, t models.Target) models.HostResult {
			if fake.Has(t.Host) {
				return report(fake.Run(ctx, t, models.Credentials{}, plan))
			}
			return report(real.Run(ctx, t, res.For(t), plan))
		},
		Skipped: func(t models.Target) models.HostResult {
			return conman.HostFailed(t, models.StatusCancelled, nil)
		},
		Crashed: func(t models.Target) models.HostResult {
			return report(conman.HostFailed(t, models.StatusCrashed, models.NewAppError("errman.internal", nil)))
		},
	})
}

// loadDB reads the DB files. The user's own files stay off until the app can
// ask them to accept the custom commands notice. An installed copy checks the
// managed files against their signed record first.
func loadDB(env *boot.Env) (*dbman.DB, *models.AppError) {
	if env.DBSetupErr != nil {
		return nil, env.DBSetupErr
	}
	opts := dbOptions(env)
	if env.CheckDBRecord {
		opts.Integrity = dbman.Integrity(env.StateDir, env.Conf.General.Files, env.DBKeys)
	}
	return dbman.Load(opts)
}

func dbOptions(env *boot.Env) dbman.Options {
	return dbOptionsFor(env, env.AppVersion)
}

// dbOptionsFor are the DB load options as an app of appVersion would use them.
func dbOptionsFor(env *boot.Env, appVersion string) dbman.Options {
	general := env.Conf.General
	return dbman.Options{
		DBDir:      env.DBDir,
		CustomDir:  env.CustomDBDir,
		LoadCustom: false,
		Files:      general.Files,
		Platform:   general.DefaultOS,
		AppVersion: appVersion,
		Schema:     general.SupportedDBSchema,
		Internal:   argman.ReservedNames(),
	}
}

// dbManager sets up the DB commands, checking DB versions against an app of
// appVersion. The checks come from dbman, passed in so gitman does not depend
// on it.
func dbManager(env *boot.Env, appVersion string) *gitman.Manager {
	files := env.Conf.General.Files
	managed := dbman.ManagedNames(files)
	opts := dbOptionsFor(env, appVersion)
	return &gitman.Manager{
		Repo:        gitman.NewRepo(env.DBDir, env.DBRepoURL, env.DBBranch, managed),
		DBDir:       env.DBDir,
		Managed:     managed,
		Keys:        env.DBKeys,
		AppVersion:  appVersion,
		Schema:      env.Conf.General.SupportedDBSchema,
		StateDir:    env.StateDir,
		DirMode:     env.Modes.Dir,
		FileMode:    env.Modes.Key,
		CheckRecord: env.CheckDBRecord,
		Validate: func(contents map[string][]byte) *models.AppError {
			return dbman.Validate(opts, dbman.FilesFrom(files, contents))
		},
		CustomProblems: func(contents map[string][]byte) []string {
			return dbman.CustomProblems(opts, contents)
		},
		Ask: tools.Terminal{},
		Out: pkgman.OS_Stderr,
	}
}

// appManager sets up the app version commands. A development run gets no
// install root unless it points at a test one, and may read local test
// releases in place of GitHub.
func appManager(env *boot.Env) *installman.Manager {
	u := env.Conf.Updates
	var source models.ReleaseSource = installman.NewGitHub(u.APIBase, u.AppRepo, env.AppVersion,
		pkgman.Time_Duration(u.ConnectTimeoutSec)*pkgman.Time_Second, pkgman.Time_Duration(u.HTTPTimeoutSec)*pkgman.Time_Second)
	if env.ReleasesDir != "" {
		source = installman.LocalReleases{Dir: env.ReleasesDir}
	}
	return &installman.Manager{
		Root:        env.AppRoot,
		Running:     env.AppVersion,
		Source:      source,
		Keys:        env.AppKeys,
		GOOS:        pkgman.Runtime_GOOS,
		GOARCH:      pkgman.Runtime_GOARCH,
		MaxDownload: int64(u.MaxDownloadMB) << 20,
		NavBreak:    env.Conf.General.NavBreakVersions,
		Out:         pkgman.OS_Stderr,
	}
}

// updatesFile keeps the days of the last look for updates, in the state folder.
const updatesFile = "updates.json"

// updateChecker sets up the daily look for new app and DB versions.
func updateChecker(env *boot.Env) *noticeman.Checker {
	apps := appManager(env)
	return &noticeman.Checker{
		// A user.conf that cannot be read may have it turned off, so it stays off.
		Off:     !env.Conf.User.UpdateNotices || env.UserConfErr != nil,
		File:    pkgman.Path_filepath_Join(env.StateDir, updatesFile),
		Mode:    env.Modes.File,
		Timeout: pkgman.Time_Duration(env.Conf.Updates.NoticeTimeoutSec) * pkgman.Time_Second,
		Now:     pkgman.Time_Now,
		Log:     errman.InfoToFile,
		CurrentApp: func() string {
			if apps.Ready() != nil {
				return ""
			}
			return apps.Current()
		},
		NewestApp: apps.Newest,
		FetchDB: func(ctx pkgman.Context_Context) *models.AppError {
			return dbManager(env, env.AppVersion).Repo.Fetch(ctx)
		},
		NewerDB: func() (models.DBUpdate, bool) {
			return dbManager(env, env.AppVersion).Newer()
		},
	}
}

// printSegments writes each part to its stream, in order.
func printSegments(segments []models.OutputSegment) int {
	for _, s := range segments {
		out := pkgman.OS_Stdout
		if s.Stream == models.StreamStderr {
			out = pkgman.OS_Stderr
		}
		if _, err := out.WriteString(s.Text); err != nil {
			return errman.Report(models.NewAppError("errman.internal", err))
		}
	}
	return models.ExitOK
}

// interrupted ends a run stopped with Ctrl-C. The newline moves past the ^C.
func interrupted() int {
	pkgman.Fmt_Fprintln(pkgman.OS_Stderr)
	return models.ExitInterrupted
}

// sourceDir returns the folder this file was built from (the project folder).
func sourceDir() string {
	_, file, _, ok := pkgman.Runtime_Caller(0)
	if !ok || !pkgman.Path_filepath_IsAbs(file) {
		return ""
	}
	return pkgman.Path_filepath_Dir(file)
}
