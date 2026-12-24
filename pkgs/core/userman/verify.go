package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

const verifyFile = "verify.json"

// verifyEntry is the last good sign-in check of one account.
type verifyEntry struct {
	SecretSHA256 string           `json:"secret_sha256"`
	Checked      pkgman.Time_Time `json:"checked"`
}

// Verifier signs in to a host with creds and runs a harmless command. It
// returns StatusOK when that worked.
type Verifier func(ctx pkgman.Context_Context, creds models.Credentials, host models.Target) models.HostStatus

func (m *Manager) verifyPath() string {
	return pkgman.Path_filepath_Join(m.StateDir, verifyFile)
}

// loadVerified reads the state file. A missing or unreadable file means
// nothing was checked yet, so every account is checked again.
func (m *Manager) loadVerified() map[string]verifyEntry {
	state := map[string]verifyEntry{}
	data, err := pkgman.OS_ReadFile(m.verifyPath())
	if err != nil || pkgman.JSON_Unmarshal(data, &state) != nil {
		return map[string]verifyEntry{}
	}
	return state
}

func (m *Manager) saveVerified(state map[string]verifyEntry) error {
	data, err := pkgman.JSON_MarshalIndent(state, "", "    ")
	if err != nil {
		return models.NewAppError("errman.internal", err)
	}
	if err := tools.EnsureDir(m.StateDir, m.Store.DirMode); err != nil {
		return err
	}
	return tools.WriteFileAtomic(m.verifyPath(), append(data, '\n'), m.Store.FileMode)
}

func (m *Manager) forgetVerified(name string) {
	state := m.loadVerified()
	if _, ok := state[name]; ok {
		delete(state, name)
		m.saveVerified(state)
	}
}

// loginHash covers everything the sign-in uses: the stored secret blobs and,
// for a key account, the key file's contents.
func loginHash(a Account) (string, error) {
	h := pkgman.Crypto_sha256_New()
	h.Write([]byte("auth=" + string(a.Auth) + "\n"))
	for _, f := range []string{FieldPassword, FieldKeyPassphrase} {
		h.Write([]byte(f + "=" + a.Secrets[f] + "\n"))
	}
	if needsKey(a.Auth) {
		for _, path := range []string{a.SSHKeyFile, a.SSHCertFile} {
			if path == "" {
				continue
			}
			sum, err := tools.FileSHA256(path)
			if err != nil {
				return "", err
			}
			h.Write([]byte(path + "=" + sum + "\n"))
		}
	}
	return pkgman.Encoding_hex_EncodeToString(h.Sum(nil)), nil
}

// VerifyLogins checks each account's sign-in when it is due: the first time,
// after its secrets or key changed, or once the last good check is older
// than security.password_verify_hours. Each account is tried on the hosts
// in security.verify_hosts or, when that list is empty, on the run's own
// hosts for that account, until one answers. A refused sign-in stops the
// run. When no host could be reached the check waits for the next run.
func (m *Manager) VerifyLogins(ctx pkgman.Context_Context, res *Resolved, targets []models.Target, verify Verifier) error {
	if !res.settings.PasswordVerification {
		errman.Debug("login checks are turned off")
		return nil
	}
	state := m.loadVerified()
	changed := false
	maxAge := pkgman.Time_Duration(m.Store.Conf.Security.PasswordVerifyHours) * pkgman.Time_Hour

	for _, name := range res.names() {
		a := res.accounts[name]
		hash, err := loginHash(a)
		if err != nil {
			return err
		}
		if e, ok := state[name]; ok && e.SecretSHA256 == hash && pkgman.Time_Since(e.Checked) < maxAge {
			errman.Debug("login of " + name + " not due for a check")
			continue
		}
		hosts := m.verifyHosts(name, res, targets)
		if len(hosts) == 0 {
			continue
		}
		var reached bool
		for _, host := range hosts {
			status := verify(ctx, res.Creds[name], host)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if status == models.StatusAuthFailed {
				return models.NewAppError("userman.auth_failed", nil).With("account", name).
					With("user", res.Creds[name].SSHUsername).With("host", host.Label())
			}
			if status == models.StatusOK {
				reached = true
				break
			}
		}
		if !reached {
			errman.Debug("login of " + name + " not checked: no host answered")
			continue
		}
		errman.Debug("login of " + name + " checked")
		state[name] = verifyEntry{SecretSHA256: hash, Checked: stamp()}
		changed = true
	}
	if changed {
		return m.saveVerified(state)
	}
	return nil
}

// verifyHosts are the hosts an account is checked on.
func (m *Manager) verifyHosts(name string, res *Resolved, targets []models.Target) []models.Target {
	var hosts []models.Target
	if list := m.Store.Conf.Security.VerifyHosts; len(list) > 0 {
		for _, h := range list {
			hosts = append(hosts, models.Target{Host: h})
		}
		return hosts
	}
	for _, t := range targets {
		if res.AccountOf(t) == name {
			hosts = append(hosts, t)
		}
	}
	return hosts
}
