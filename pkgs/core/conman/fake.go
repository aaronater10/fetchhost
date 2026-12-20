package conman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// maxTestNumber is the highest number a test host name may end with.
const maxTestNumber = 100

// FakeRunner answers for the test hosts in the conf without connecting
// anywhere. Every command on a test host gets that host's output.
type FakeRunner struct {
	Tests             map[string]models.ConfTest
	CommandTimeoutSec int // used when a command has no limit of its own
}

// Has reports whether host is a test host.
func (f FakeRunner) Has(host string) bool {
	_, ok := f.find(host)
	return ok
}

// find returns the test for host. A test host may also end with a number, so
// test_normal1 to test_normal100 all answer like test_normal.
func (f FakeRunner) find(host string) (models.ConfTest, bool) {
	if test, ok := f.Tests[host]; ok {
		return test, true
	}
	name := pkgman.Strings_TrimRight(host, "0123456789")
	n, err := pkgman.Strconv_Atoi(host[len(name):])
	if err != nil || n > maxTestNumber {
		return models.ConfTest{}, false
	}
	test, ok := f.Tests[name]
	return test, ok
}

// Run implements models.Runner. The credentials are not used.
func (f FakeRunner) Run(ctx pkgman.Context_Context, target models.Target, _ models.Credentials, plan models.Plan) models.HostResult {
	test, ok := f.find(target.Host)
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
