package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

func TestApply(t *testing.T) {
	base := testConf()
	s := Settings{
		MaxJobsAtTime: 50, MaxTargets: 200, MaxOutputMB: 5, CommandTimeoutSec: 90,
		ExecShell: []string{"bash", "-lc"}, HostKeyPolicy: "strict",
		TerminalTitle: true, ConfirmSensitive: false, PasswordVerification: false,
		StoreKeyPassphrase: false, ConfirmUpdates: false, UpdateNotices: false,
		DefaultAccount: "alice", CustomDBAcknowledged: true, CustomDBDir: "/data",
	}
	got := Apply(base, s)
	if got.Jobman.MaxJobsAtTime != 50 || got.Argman.MaxTargets != 200 || got.Conman.MaxOutputMB != 5 ||
		got.Conman.CommandTimeoutSec != 90 || pkgman.Strings_Join(got.Conman.ExecShell, " ") != "bash -lc" ||
		got.Conman.HostKeyPolicy != "strict" || !got.User.TerminalTitle || got.User.ConfirmSensitive ||
		got.User.PasswordVerification || got.User.StoreKeyPassphrase || got.User.ConfirmUpdates || got.User.UpdateNotices {
		t.Errorf("got %+v", got)
	}
	// The limits and everything else stay.
	if got.Jobman.MaxJobsLimit != 500 || got.Argman.MaxTargetsLimit != 100000 || got.Conman.MaxOutputLimitMB != 20 ||
		got.Conman.CommandTimeoutLimitSec != 3600 || got.Security.PasswordVerifyHours != 24 {
		t.Errorf("other values changed: %+v", got)
	}
	// The shell list is a copy.
	s.ExecShell[0] = "zsh"
	if got.Conman.ExecShell[0] != "bash" {
		t.Error("the shell list is shared")
	}
	if base.Conman.ExecShell[0] != "sh" || base.Jobman.MaxJobsAtTime != 10 {
		t.Error("the app conf passed in changed")
	}

	// 0 and empty keep the app values; the true/false settings always apply.
	got = Apply(base, Settings{TerminalTitle: true, ConfirmUpdates: true, UpdateNotices: true})
	if got.Jobman.MaxJobsAtTime != 10 || got.Argman.MaxTargets != 10000 || got.Conman.MaxOutputMB != 1 ||
		got.Conman.CommandTimeoutSec != 30 || pkgman.Strings_Join(got.Conman.ExecShell, " ") != "sh -c" ||
		got.Conman.HostKeyPolicy != "accept-new" || !got.User.TerminalTitle || !got.User.ConfirmUpdates || !got.User.UpdateNotices ||
		got.User.PasswordVerification || got.User.ConfirmSensitive || got.User.StoreKeyPassphrase {
		t.Errorf("got %+v", got)
	}
	got = Apply(base, Settings{ExecShell: []string{}})
	if pkgman.Strings_Join(got.Conman.ExecShell, " ") != "sh -c" {
		t.Error("an empty list replaced the shell")
	}
}
