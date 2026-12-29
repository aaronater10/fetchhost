package userman

import (
	"fetchhost/pkgs/core/models"
)

// Apply returns conf with the user's settings in place of the app values.
// A 0 or empty setting keeps the app value.
func Apply(conf models.Conf, s Settings) models.Conf {
	if s.MaxJobsAtTime > 0 {
		conf.Jobman.MaxJobsAtTime = s.MaxJobsAtTime
	}
	if s.MaxTargets > 0 {
		conf.Argman.MaxTargets = s.MaxTargets
	}
	if s.MaxOutputMB > 0 {
		conf.Conman.MaxOutputMB = s.MaxOutputMB
	}
	if s.CommandTimeoutSec > 0 {
		conf.Conman.CommandTimeoutSec = s.CommandTimeoutSec
	}
	if len(s.ExecShell) > 0 {
		conf.Conman.ExecShell = append([]string(nil), s.ExecShell...)
	}
	if s.HostKeyPolicy != "" {
		conf.Conman.HostKeyPolicy = s.HostKeyPolicy
	}
	conf.User.TerminalTitle = s.TerminalTitle
	conf.User.ConfirmSensitive = s.ConfirmSensitive
	conf.User.PasswordVerification = s.PasswordVerification
	conf.User.StoreKeyPassphrase = s.StoreKeyPassphrase
	conf.User.ConfirmUpdates = s.ConfirmUpdates
	conf.User.UpdateNotices = s.UpdateNotices
	return conf
}
