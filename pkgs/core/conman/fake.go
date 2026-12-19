package conman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// FakeRunner answers for the test hosts in the conf without connecting
// anywhere. Every command on a test host gets that host's output.
type FakeRunner struct {
	Tests             map[string]models.ConfTest
	CommandTimeoutSec int // used when a command has no limit of its own
}

// Has reports whether host is a test host.
func (f FakeRunner) Has(host string) bool {
	_, ok := f.Tests[host]
	return ok
}

// Run implements models.Runner. The credentials are not used.
func (f FakeRunner) Run(ctx pkgman.Context_Context, target models.Target, _ models.Credentials, plan models.Plan) models.HostResult {
	test, ok := f.Tests[target.Host]
	if !ok || test.Fail == models.TestFailUnreachable {
		return HostFailed(target, models.StatusConnectFailed, models.NewAppError("conman.host_unreachable", nil))
	}
	return runPlan(ctx, target, plan, f.CommandTimeoutSec, func(ctx pkgman.Context_Context, item models.RunItem) (string, error) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-pkgman.Time_After(pkgman.Time_Duration(test.DelaySec) * pkgman.Time_Second):
		}
		switch {
		case test.Fail == models.TestFailTimeout:
			return "", pkgman.Context_DeadlineExceeded // without the wait
		case item.ParentNote != "":
			return item.ParentNote, nil
		}
		return test.Output, nil
	})
}
