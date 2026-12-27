package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// Resolved holds one Credentials per account used in a run.
type Resolved struct {
	Default string
	Creds   map[string]models.Credentials

	accounts map[string]Account
	settings Settings
}

// AccountOf is the account a target signs in with.
func (r *Resolved) AccountOf(t models.Target) string {
	if t.Account != "" {
		return t.Account
	}
	return r.Default
}

// For returns the sign-in for a target.
func (r *Resolved) For(t models.Target) models.Credentials {
	return r.Creds[r.AccountOf(t)]
}

// Wipe clears every secret.
func (r *Resolved) Wipe() {
	for name, c := range r.Creds {
		c.Password.Wipe()
		c.Passphrase.Wipe()
		delete(r.Creds, name)
	}
}

func (r *Resolved) names() []string {
	names := make([]string, 0, len(r.Creds))
	for n := range r.Creds {
		names = append(names, n)
	}
	pkgman.Sort_Strings(names)
	return names
}

// Resolve finds the account of every target and decrypts what each one
// needs. A target without account@ uses the default account. A typed account
// must match a saved name exactly. A secret the account needs but does not
// have is asked for and stored.
func (m *Manager) Resolve(ctx pkgman.Context_Context, uc *UserConf, targets []models.Target) (*Resolved, error) {
	res := &Resolved{
		Default:  uc.Settings.DefaultAccount,
		Creds:    map[string]models.Credentials{},
		accounts: map[string]Account{},
		settings: uc.Settings,
	}
	for _, t := range targets {
		name := res.AccountOf(t)
		if _, done := res.Creds[name]; done {
			continue
		}
		if t.Account == "" && (name == "" || !saved(uc, name)) {
			res.Wipe()
			if name == "" {
				return nil, models.NewAppError("userman.no_default", nil)
			}
			return nil, models.NewAppError("userman.default_missing", nil).With("account", name)
		}
		a, ok := uc.Accounts[name]
		if !ok {
			res.Wipe()
			shown := name
			if !ValidName(name) {
				shown = pkgman.Strings_Trim(quoteName(name), "\"")
			}
			return nil, models.NewAppError("argman.account_unknown", nil).With("account", shown)
		}
		creds, changed, err := m.credentials(ctx, uc, name, a)
		if err != nil {
			res.Wipe()
			return nil, err
		}
		res.Creds[name] = creds
		res.accounts[name] = changed
	}
	return res, nil
}

// credentials decrypts what the account's sign-in mode uses. It returns the
// account as saved, which differs when a missing secret was just stored.
func (m *Manager) credentials(ctx pkgman.Context_Context, uc *UserConf, name string, a Account) (models.Credentials, Account, error) {
	c := models.Credentials{
		Account: name, SSHUsername: a.SSHUsername, AuthMode: a.Auth,
		KeyFile: a.SSHKeyFile, CertFile: a.SSHCertFile,
	}
	if c.SSHUsername == "" {
		c.SSHUsername = name
	}

	locked := false
	if needsKey(a.Auth) {
		if a.SSHKeyFile == "" {
			return c, a, models.NewAppError("userman.key_file_unset", nil).With("account", name)
		}
		if a.SSHCertFile != "" {
			if err := checkCertDates(name, a.SSHCertFile, m.now()); err != nil {
				return c, a, err
			}
		}
		var err error
		if locked, err = keyNeedsPassphrase(a.SSHKeyFile); err != nil {
			return c, a, err
		}
	}
	wantPassword := needsPassword(a.Auth)
	wantPassphrase := locked && uc.Settings.StoreKeyPassphrase
	if !wantPassword && !wantPassphrase {
		// Nothing stored to open. A locked key's passphrase is asked each run.
		if locked {
			var err error
			if c.Passphrase, _, err = m.askPassphrase(ctx, a.SSHKeyFile, false); err != nil {
				return c, a, err
			}
		}
		return c, a, nil
	}

	key, err := m.Store.keyFor(name, a)
	if err != nil {
		return c, a, err
	}
	defer key.Wipe()

	newSecrets := map[string]models.Secret{}
	defer wipeAll(newSecrets)

	if wantPassword {
		if blob := a.Secrets[FieldPassword]; blob != "" {
			if c.Password, err = Open(key, name, FieldPassword, blob); err != nil {
				return c, a, err
			}
		} else {
			m.say("FH user " + quoteName(name) + " has no stored password.")
			if c.Password, err = m.askSecret(ctx, "Password for FH user "+quoteName(name)+":", false); err != nil {
				return c, a, err
			}
			newSecrets[FieldPassword] = copySecret(c.Password)
		}
	}
	if locked {
		switch blob := a.Secrets[FieldKeyPassphrase]; {
		case wantPassphrase && blob != "":
			c.Passphrase, err = Open(key, name, FieldKeyPassphrase, blob)
		default:
			c.Passphrase, _, err = m.askPassphrase(ctx, a.SSHKeyFile, false)
			if err == nil && wantPassphrase {
				newSecrets[FieldKeyPassphrase] = copySecret(c.Passphrase)
			}
		}
		if err != nil {
			c.Password.Wipe()
			return c, a, err
		}
	}

	if len(newSecrets) > 0 {
		saved := cloneAccount(a)
		if err := sealAll(key, name, newSecrets, saved.Secrets); err != nil {
			return c, a, err
		}
		uc.Accounts[name] = saved
		if err := m.Store.Save(uc); err != nil {
			return c, a, err
		}
		a = saved
	}
	return c, a, nil
}

func copySecret(s models.Secret) models.Secret {
	return models.NewSecret(append([]byte(nil), s.Bytes()...))
}

func cloneAccount(a Account) Account {
	secrets := make(map[string]string, len(a.Secrets)+1)
	for k, v := range a.Secrets {
		secrets[k] = v
	}
	a.Secrets = secrets
	return a
}
