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
	"fetchhost/pkgs/core/jobman"
	"fetchhost/pkgs/core/menuman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// version is the app version. A release build can set it with
// -ldflags "-X main.version=1.2.3".
var version = "0.1.0"

//go:embed conf/fetchhost.conf
var embeddedConf []byte

func main() {
	pkgman.OS_Exit(run())
}

// run does the whole run and returns the exit code.
func run() int {
	defer errman.Close()

	env, err := boot.Init(boot.Options{
		Conf:       embeddedConf,
		AppVersion: version,
		DevRoot:    sourceDir(),
	})
	if err != nil {
		return errman.Report(err)
	}

	raw, err := argman.Collect(pkgman.OS_Args[1:], pkgman.OS_Stdin)
	if err != nil {
		if err.ID == "argman.usage" {
			pkgman.Fmt_Fprintln(pkgman.OS_Stderr, errman.Text(err)) // as it is, without the error prefix
			return models.ExitError
		}
		return errman.Report(err)
	}
	action, err := argman.ParseAction(raw.Action)
	if err != nil {
		return errman.Report(err)
	}

	if cmd, ok := argman.SingleInternal(action); ok {
		return runInternal(env, cmd, raw.TargetArg)
	}
	return runOnHosts(env, raw, action)
}

// runInternal runs a command built into the app. A DB that does not load is
// not an error here: the command gets the reason and decides.
func runInternal(env *boot.Env, cmd argman.InternalCmd, value string) int {
	if err := cmd.CheckArg(value); err != nil {
		return errman.Report(err)
	}
	handler, ok := cmd.Handler()
	if !ok {
		return errman.Report(models.NewAppError("argman.not_ready", nil).With("item", cmd.Name))
	}
	db, dbErr := loadDB(env)
	text, err := handler(argman.HandlerInput{Value: value, DB: db, DBError: dbErr, AppVersion: env.AppVersion})
	if err != nil {
		return errman.Report(err)
	}
	return printSegments([]models.OutputSegment{{Text: text + "\n", Stream: models.StreamStdout}})
}

// runOnHosts runs DB commands on every target and prints the results.
func runOnHosts(env *boot.Env, raw argman.RawArgs, action models.ParsedAction) int {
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

	// From here Ctrl-C stops the run cleanly. Before this it just ends the app.
	ctx, stop := pkgman.OS_signal_NotifyContext(pkgman.Context_Background(), pkgman.Syscall_SIGINT, pkgman.Syscall_SIGTERM)
	defer stop()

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
	creds, err := stubCredentials(ctx, env.Conf, plan, targets)
	if ctx.Err() != nil {
		return interrupted()
	}
	if err != nil {
		return errman.Report(err)
	}
	if env.Conf.Conman.HostKeyPolicy == models.HostKeyAcceptAll {
		errman.Warn("Host keys are not checked in this run (host key policy \"accept-all\")")
	}
	results := runJobs(ctx, env.Conf, plan, targets, creds, isMulti)
	creds.Password.Wipe()
	creds.Passphrase.Wipe()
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

// runJobs runs the plan on every target, some at a time. A host that could
// not run is reported as soon as it fails.
func runJobs(ctx pkgman.Context_Context, conf models.Conf, plan models.Plan, targets []models.Target, creds models.Credentials, isMulti bool) []models.HostResult {
	fake := conman.FakeRunner{Tests: conf.Tests, Conf: conf.Conman}
	real := conman.NewSSHRunner(conf.Conman)

	report := func(r models.HostResult) models.HostResult {
		if r.Err != nil {
			errman.HostError(r.Target, isMulti, r.Err)
		}
		return r
	}
	return jobman.Run(ctx, targets, conf.Jobman.MaxJobsAtTime, jobman.Job[models.Target, models.HostResult]{
		Do: func(ctx pkgman.Context_Context, t models.Target) models.HostResult {
			if fake.Has(t.Host) {
				return report(fake.Run(ctx, t, creds, plan))
			}
			c := creds
			if t.Account != "" {
				c.Account, c.SSHUsername = t.Account, t.Account
			}
			return report(real.Run(ctx, t, c, plan))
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
// ask them to accept the custom commands notice.
func loadDB(env *boot.Env) (*dbman.DB, *models.AppError) {
	general := env.Conf.General
	return dbman.Load(dbman.Options{
		DBDir:      env.DBDir,
		CustomDir:  env.CustomDBDir,
		LoadCustom: false,
		Files:      general.Files,
		Platform:   general.DefaultOS,
		AppVersion: env.AppVersion,
		Schema:     general.SupportedDBSchema,
		Internal:   argman.ReservedNames(),
	})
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
