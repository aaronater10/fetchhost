// Package conman runs a plan on one host and says what worked. It prints
// nothing: errors and results go back to the caller.
package conman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// execFunc runs one command on the host and returns its output. The context
// ends when the command's time is up or the run is cancelled.
type execFunc func(ctx pkgman.Context_Context, item models.RunItem) (string, error)

// runPlan runs every item in order. A command that fails or times out does
// not stop the ones after it. Every runner goes through here, so they all
// follow the same rules.
func runPlan(ctx pkgman.Context_Context, target models.Target, plan models.Plan, defaultTimeoutSec int, exec execFunc) models.HostResult {
	items := make([]models.ItemResult, 0, len(plan.Items))
	for i, item := range plan.Items {
		if ctx.Err() != nil {
			return hostFailed(target, models.StatusCancelled, nil)
		}
		// Last check before the text reaches a host.
		if err := tools.CheckRunItem(item); err != nil {
			return hostFailed(target, models.StatusRefused, err)
		}

		limit := item.TimeoutSec
		if limit <= 0 {
			limit = defaultTimeoutSec
		}
		itemCtx, stop := pkgman.Context_WithTimeout(ctx, pkgman.Time_Duration(limit)*pkgman.Time_Second)
		output, err := exec(itemCtx, item)
		stop()

		switch {
		case ctx.Err() != nil:
			return hostFailed(target, models.StatusCancelled, nil)
		case pkgman.Errors_Is(err, pkgman.Context_DeadlineExceeded):
			items = append(items, timedOut(i, item, limit))
		case err != nil:
			// A broken read counts as no output.
			items = append(items, classify(i, item, ""))
		default:
			items = append(items, classify(i, item, output))
		}
	}
	return hostRan(target, plan, items)
}

// classify turns a command's output into its result.
func classify(index int, item models.RunItem, output string) models.ItemResult {
	r := models.ItemResult{Index: index, Output: pkgman.Strings_TrimRight(output, " \t\r\n\v\f")}
	if r.Failed, r.FailReason = tools.ClassifyOutput(r.Output, item.ErrMatch); r.Failed {
		r.ExitCode = models.ExitError
	}
	return r
}

func timedOut(index int, item models.RunItem, limitSec int) models.ItemResult {
	return models.ItemResult{
		Index: index, ExitCode: models.ExitError, Failed: true, FailReason: "timeout",
		Err: models.NewAppError("conman.cmd_timeout", nil).
			With("command", item.RootCmd).With("limit", pkgman.Strconv_Itoa(limitSec)),
	}
}

// hostRan sets the host's exit code and stream. A failed command counts only
// when it was typed directly, not when a parent or alias ran it.
func hostRan(target models.Target, plan models.Plan, items []models.ItemResult) models.HostResult {
	h := models.HostResult{Target: target, Status: models.StatusOK, Items: items, Stream: models.StreamStdout}
	for _, r := range items {
		if r.Failed && !plan.Items[r.Index].Aggregate {
			h.ExitCode, h.Stream = models.ExitError, models.StreamStderr
			break
		}
	}
	return h
}

// hostFailed is the result of a host that could not run. It has no items.
func hostFailed(target models.Target, status models.HostStatus, err *models.AppError) models.HostResult {
	return models.HostResult{Target: target, Status: status, Err: err,
		Stream: models.StreamStderr, ExitCode: models.ExitError}
}
