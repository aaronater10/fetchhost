package conman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// SSHRunner runs plans on real hosts over SSH. One runner serves a whole run
// and is safe to use for many hosts at once.
type SSHRunner struct {
	conf  models.ConfConman
	hosts *hostKeys

	keysLock pkgman.Sync_Mutex
	keys     map[string][]pkgman.SSH_Signer // key and certificate file -> loaded keys
}

// NewSSHRunner makes the runner for one run.
func NewSSHRunner(conf models.ConfConman) *SSHRunner {
	return &SSHRunner{
		conf:  conf,
		hosts: &hostKeys{policy: conf.HostKeyPolicy, file: conf.KnownHosts},
		keys:  map[string][]pkgman.SSH_Signer{},
	}
}

// Run implements models.Runner. The connection is closed however it ends.
func (r *SSHRunner) Run(ctx pkgman.Context_Context, target models.Target, creds models.Credentials, plan models.Plan) models.HostResult {
	client, status, err := r.connect(ctx, target, creds)
	if status != models.StatusOK {
		return HostFailed(target, status, err)
	}
	defer client.Close()

	return runPlan(ctx, target, plan, r.conf, func(ctx pkgman.Context_Context, item models.RunItem) (string, error) {
		if item.ParentNote != "" {
			return item.ParentNote, nil
		}
		return r.exec(ctx, client, creds, item)
	})
}
