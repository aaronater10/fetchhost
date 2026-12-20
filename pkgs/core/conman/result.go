// Package conman runs a plan on one host and says what worked. It prints
// nothing: errors and results go back to the caller.
package conman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// execFunc runs one command on the host and returns its output. The context
// ends when the command's time is up or the run is cancelled.
type execFunc func(ctx pkgman.Context_Context, item models.RunItem) (string, error)

// errOutputCut comes with output that was cut at the size limit.
var errOutputCut = pkgman.Errors_New("output cut at the limit")

// runPlan runs every item in order. A command that fails or times out does
// not stop the ones after it. A wrong sudo password does: trying it again
// could lock the account. Every runner goes through here, so they all
// follow the same rules.
func runPlan(ctx pkgman.Context_Context, target models.Target, plan models.Plan, conf models.ConfConman, exec execFunc) models.HostResult {
	items := make([]models.ItemResult, 0, len(plan.Items))
	for i, item := range plan.Items {
		if ctx.Err() != nil {
			return HostFailed(target, models.StatusCancelled, nil)
		}
		// Last check before the text reaches a host.
		if err := tools.CheckRunItem(item); err != nil {
			return HostFailed(target, models.StatusRefused, err)
		}

		limit := item.TimeoutSec
		if limit <= 0 {
			limit = conf.CommandTimeoutSec
		}
		itemCtx, stop := pkgman.Context_WithTimeout(ctx, pkgman.Time_Duration(limit)*pkgman.Time_Second)
		output, err := exec(itemCtx, item)
		stop()

		var known *models.AppError
		switch {
		case ctx.Err() != nil:
			return HostFailed(target, models.StatusCancelled, nil)
		case pkgman.Errors_Is(err, pkgman.Context_DeadlineExceeded):
			items = append(items, failedWith(i, "timeout", models.NewAppError("conman.cmd_timeout", nil).
				With("command", item.RootCmd).With("limit", pkgman.Strconv_Itoa(limit))))
		case pkgman.Errors_As(err, &known) && known.ID == "conman.sudo_password":
			return HostFailed(target, models.StatusAuthFailed, known)
		case known != nil:
			items = append(items, failedWith(i, known.ID, known))
		case pkgman.Errors_Is(err, errOutputCut):
			r := classify(i, item, output)
			r.Output += "\n" + cutNote(conf.MaxOutputMB)
			items = append(items, r)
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

// failedWith is the result of a command that has its own error message.
func failedWith(index int, reason string, err *models.AppError) models.ItemResult {
	return models.ItemResult{Index: index, ExitCode: models.ExitError, Failed: true, FailReason: reason, Err: err}
}

// cutNote is the line shown under output that was cut.
func cutNote(limitMB int) string {
	err := models.NewAppError("conman.output_cut", nil).With("limit", pkgman.Strconv_Itoa(limitMB))
	errman.Resolve(err)
	return errman.Inline(err.Title, err.Msg)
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

// HostFailed is the result of a host that could not run. It has no items.
func HostFailed(target models.Target, status models.HostStatus, err *models.AppError) models.HostResult {
	return models.HostResult{Target: target, Status: status, Err: err,
		Stream: models.StreamStderr, ExitCode: models.ExitError}
}
