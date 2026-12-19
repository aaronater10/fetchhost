package argman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// RequireTarget checks that commands which run on hosts were given a target.
func RequireTarget(raw RawArgs, action models.ParsedAction) *models.AppError {
	if pkgman.Strings_Trim(raw.TargetArg, ", \t") != "" && raw.TargetArg[0] != ' ' {
		return nil
	}
	id := "argman.arg_missing"
	if len(action.Items) > 1 {
		id = "argman.args_missing"
	}
	return models.NewAppError(id, nil).With("item", raw.Action)
}

// BuildPlan turns resolved commands into the ordered OS commands to run.
// Every item runs on every target. Nothing the user typed goes into a command.
func BuildPlan(db *dbman.DB, actionRaw string, items []ResolvedItem) (models.Plan, *models.AppError) {
	plan := models.Plan{ActionRaw: actionRaw}
	group := 0
	for _, item := range items {
		for _, p := range expand(db, item.Entry) {
			runs, err := runItems(db, item, p)
			if err != nil {
				return models.Plan{}, err
			}
			for _, r := range runs {
				r.Group = group
				if err := checkDanger(r); err != nil {
					return models.Plan{}, err
				}
				plan.NeedsElevation = plan.NeedsElevation || r.Elevate
				plan.Sensitive = plan.Sensitive || (p.cmd.Sensitive && r.ParentNote == "")
				plan.Items = append(plan.Items, r)
			}
			group++
		}
	}
	return plan, nil
}

// planned is one command to run and how it was reached.
type planned struct {
	cmd       *dbman.Command
	aggregate bool // through a parent or alias
	viaParent bool
}

// expand lists the commands an entry runs. An alias may name a parent.
func expand(db *dbman.DB, entry dbman.Entry) []planned {
	if entry.Kind != dbman.AliasKind {
		isParent := entry.Command.IsParent
		return wrap(db.Expand(entry), isParent, isParent)
	}
	var out []planned
	for _, name := range entry.Alias.Run {
		e := db.Resolve(name)
		out = append(out, wrap(db.Expand(e), true, e.Command.IsParent)...)
	}
	return out
}

func wrap(cmds []*dbman.Command, aggregate, viaParent bool) []planned {
	out := make([]planned, 0, len(cmds))
	for _, c := range cmds {
		out = append(out, planned{cmd: c, aggregate: aggregate, viaParent: viaParent})
	}
	return out
}

// runItems returns the OS commands of one command, or a single note.
func runItems(db *dbman.DB, item ResolvedItem, p planned) ([]models.RunItem, *models.AppError) {
	c := p.cmd
	base := models.RunItem{
		UserCmd: item.Name, RootCmd: c.Name, Type: item.Type, Aggregate: p.aggregate,
	}

	note := ""
	switch {
	case !c.Available && !p.aggregate:
		return nil, models.NewAppError("argman.not_available", nil).
			With("item", c.Name).With("platform", db.Platform)
	case !c.Available:
		note = "Not available for " + db.Platform
	case p.viaParent:
		note = pkgman.Strings_TrimSpace(c.ParentNote)
	}
	if note != "" {
		// A note has no OS command, sudo or error text to match.
		base.Header, base.ParentNote = c.Name, note
		base.Command, base.Custom = dbman.EchoCommand(note), c.Custom
		return []models.RunItem{base}, nil
	}

	runs := make([]models.RunItem, 0, len(c.OSIDs))
	for _, id := range c.OSIDs {
		o, ok := db.OSCommand(id)
		if !ok {
			return nil, models.NewAppError("errman.internal", pkgman.Errors_New("OS command \""+id+"\" is not loaded"))
		}
		r := base
		r.RootOSCmd, r.Command, r.Header, r.Custom = o.ID, o.Cmd, o.Header, o.Custom
		r.ErrMatch = c.ErrMatch
		r.Elevate, r.TimeoutSec = c.Elevate, c.TimeoutSec
		if o.Elevate != nil {
			r.Elevate = *o.Elevate
		}
		if o.TimeoutSec > 0 {
			r.TimeoutSec = o.TimeoutSec
		}
		runs = append(runs, r)
	}
	return runs, nil
}

// checkDanger checks the final command text again, after the load check.
func checkDanger(r models.RunItem) *models.AppError {
	check := tools.DangerCheck
	if r.Custom {
		check = tools.DangerCheckCustom
	}
	err := check(r.Command)
	if err == nil {
		return nil
	}
	var app *models.AppError
	if pkgman.Errors_As(err, &app) {
		return app
	}
	return models.NewAppError("errman.internal", err)
}
