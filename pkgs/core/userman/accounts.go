package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// serviceAccountNote is shown when an FH user is added.
var serviceAccountNote = []string{
	"Recommended: use a dedicated SSH service account (and its own key or certificate)",
	"just for fetchhost. If you suspect misuse, you can disable that one SSH account",
	"or revoke that one credential without affecting anyone else.",
	"",
}

// fhUserNote explains what an FH user is, before one is named.
var fhUserNote = []string{
	"An FH user is tied to one SSH account. The default FH user is used",
	"automatically on hosts, or type another before the @ (prod@web1).",
	"Tip: you can make it the same as the SSH username for simplicity.",
	"",
}

func stamp() pkgman.Time_Time {
	return pkgman.Time_Now().UTC().Truncate(pkgman.Time_Second)
}

// find loads user.conf and the named account. An empty name means the
// default account.
func (m *Manager) find(name string) (string, *UserConf, Account, error) {
	uc, err := m.Store.Load()
	if err != nil {
		return "", nil, Account{}, err
	}
	if len(uc.Accounts) == 0 {
		return "", nil, Account{}, models.NewAppError("userman.no_accounts", nil)
	}
	if name == "" {
		name = uc.Settings.DefaultAccount
		if name == "" {
			return "", nil, Account{}, models.NewAppError("userman.no_default", nil)
		}
	}
	a, ok := uc.Accounts[name]
	if !ok {
		return "", nil, Account{}, models.NewAppError("argman.account_unknown", nil).With("account", name)
	}
	return name, uc, a, nil
}

// sealAll encrypts each secret under key. Empty ones are skipped.
func sealAll(key models.Secret, account string, secrets map[string]models.Secret, into map[string]string) error {
	for field, s := range secrets {
		if s.Empty() {
			continue
		}
		blob, err := Seal(key, account, field, s)
		if err != nil {
			return err
		}
		into[field] = blob
	}
	return nil
}

////////////////////////////////////////////////////////////////////
// Add

// Add asks for a new account's sign-in and saves it with a new key. The
// first account becomes the default.
func (m *Manager) Add(ctx pkgman.Context_Context, name string) (string, error) {
	return m.add(ctx, name, true)
}

// add is Add. init has shown the service account advice already.
func (m *Manager) add(ctx pkgman.Context_Context, name string, advice bool) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	uc, err := m.Store.Load()
	if err != nil {
		return "", err
	}
	if _, ok := uc.Accounts[name]; ok {
		return "", models.NewAppError("userman.account_exists", nil).With("account", name)
	}
	if advice {
		m.say(serviceAccountNote...)
		m.say(fhUserNote...)
	}
	m.say("Adding FH user " + quoteName(name) + ".")

	a := Account{Secrets: map[string]string{}}
	secrets := map[string]models.Secret{}
	defer wipeAll(secrets)

	if a.SSHUsername, err = m.askUser(ctx, name, false); err != nil {
		return "", err
	}
	if a.Auth, err = m.askMode(ctx, ""); err != nil {
		return "", err
	}
	if needsPassword(a.Auth) {
		if secrets[FieldPassword], err = m.askNewSecret(ctx, "Password", false); err != nil {
			return "", err
		}
	}
	var notes []string
	if needsKey(a.Auth) {
		var pass models.Secret
		if a.SSHKeyFile, a.SSHCertFile, pass, notes, err = m.askKey(ctx, "", "", uc.Settings.StoreKeyPassphrase); err != nil {
			return "", err
		}
		secrets[FieldKeyPassphrase] = pass
	}

	key, err := GenerateKey()
	if err != nil {
		return "", err
	}
	defer key.Wipe()
	if err := sealAll(key, name, secrets, a.Secrets); err != nil {
		return "", err
	}
	a.Created = stamp()
	a.KeyCreated = a.Created

	// The account is not saved yet, so any key file left there is from an
	// add that was stopped.
	if err := m.Store.SaveKey(name, key, true); err != nil {
		return "", err
	}
	uc.Accounts[name] = a
	isDefault := uc.Settings.DefaultAccount == "" || !saved(uc, uc.Settings.DefaultAccount)
	if isDefault {
		uc.Settings.DefaultAccount = name
	}
	if err := m.Store.Save(uc); err != nil {
		m.Store.RemoveKey(name)
		return "", err
	}

	msg := "Added FH user " + quoteName(name) + " (SSH username " + quoteName(a.SSHUsername) + ")."
	if isDefault {
		msg += " It is the default."
	}
	m.say("")
	return joinLines(append(notes, msg)), nil
}

// askKey asks the key questions. A locked key's passphrase is checked, and
// returned only when it is to be stored.
func (m *Manager) askKey(ctx pkgman.Context_Context, curFile, curCert string, store bool) (file, cert string, pass models.Secret, notes []string, err error) {
	file, locked, err := m.askKeyFile(ctx, curFile)
	if err != nil {
		return "", "", models.Secret{}, nil, err
	}
	var signer pkgman.SSH_Signer
	if locked {
		if pass, signer, err = m.askPassphrase(ctx, file, false); err != nil {
			return "", "", models.Secret{}, nil, err
		}
		if !store {
			pass.Wipe()
			pass = models.Secret{}
			notes = append(notes, "The key's passphrase is not stored (store_key_passphrase is false). You will be asked for it each run.")
		}
	} else if signer, err = loadSigner(file, models.Secret{}); err != nil {
		return "", "", models.Secret{}, nil, err
	}
	if cert, err = m.askCert(ctx, curCert, signer); err != nil {
		pass.Wipe()
		return "", "", models.Secret{}, nil, err
	}
	return file, cert, pass, notes, nil
}

func saved(uc *UserConf, name string) bool {
	_, ok := uc.Accounts[name]
	return ok
}

////////////////////////////////////////////////////////////////////
// Update

// Update asks every question again. Enter keeps the current answer and r
// clears a stored secret. Secrets a new sign-in mode does not use are
// deleted, and the result says which.
func (m *Manager) Update(ctx pkgman.Context_Context, name string) (string, error) {
	name, uc, a, err := m.find(name)
	if err != nil {
		return "", err
	}
	key, err := m.Store.keyFor(name, a)
	if err != nil {
		return "", err
	}
	defer key.Wipe()
	m.say("Updating FH user " + quoteName(name) + ". Enter keeps an answer.")

	if a.SSHUsername, err = m.askUser(ctx, a.SSHUsername, true); err != nil {
		return "", err
	}
	mode, err := m.askMode(ctx, a.Auth)
	if err != nil {
		return "", err
	}

	if a.Secrets == nil {
		a.Secrets = map[string]string{}
	}
	secrets := map[string]models.Secret{}
	defer wipeAll(secrets)
	var notes []string

	// What the new mode no longer uses.
	if !needsPassword(mode) && a.Secrets[FieldPassword] != "" {
		delete(a.Secrets, FieldPassword)
		notes = append(notes, "Deleted the stored password: "+string(mode)+" sign-in does not use it.")
	}
	if !needsKey(mode) {
		if a.Secrets[FieldKeyPassphrase] != "" {
			delete(a.Secrets, FieldKeyPassphrase)
			notes = append(notes, "Deleted the stored key passphrase: password sign-in does not use it.")
		}
		if a.SSHKeyFile != "" || a.SSHCertFile != "" {
			a.SSHKeyFile, a.SSHCertFile = "", ""
			notes = append(notes, "Removed the key and certificate file settings: password sign-in does not use them.")
		}
	}

	if needsPassword(mode) {
		note, err := m.updatePassword(ctx, a, secrets)
		if err != nil {
			return "", err
		}
		notes = append(notes, note...)
	}
	if needsKey(mode) {
		note, err := m.updateKey(ctx, &a, uc.Settings.StoreKeyPassphrase, key, name, secrets)
		if err != nil {
			return "", err
		}
		notes = append(notes, note...)
	}
	a.Auth = mode

	if err := sealAll(key, name, secrets, a.Secrets); err != nil {
		return "", err
	}
	uc.Accounts[name] = a
	if err := m.Store.Save(uc); err != nil {
		return "", err
	}
	m.say("")
	return joinLines(append(notes, "Updated FH user "+quoteName(name)+".")), nil
}

// updatePassword asks for a new password. With one stored, Enter keeps it
// and r clears it; a cleared password is asked for at the next run.
func (m *Manager) updatePassword(ctx pkgman.Context_Context, a Account, secrets map[string]models.Secret) ([]string, error) {
	if a.Secrets[FieldPassword] == "" {
		pw, err := m.askNewSecret(ctx, "Password", true)
		if err != nil {
			return nil, err
		}
		if pw.Empty() {
			return []string{"No password stored. You will be asked for it at the next run."}, nil
		}
		secrets[FieldPassword] = pw
		return nil, nil
	}
	for i := 0; i < tries; i++ {
		pw, err := m.askSecret(ctx, "New password (Enter = keep, r = clear):", true)
		if err != nil {
			return nil, err
		}
		switch string(pw.Bytes()) {
		case "":
			return nil, nil
		case "r":
			pw.Wipe()
			delete(a.Secrets, FieldPassword)
			return []string{"Cleared the stored password. You will be asked for it at the next run."}, nil
		}
		again, err := m.askSecret(ctx, "Type it again:", false)
		if err != nil {
			pw.Wipe()
			return nil, err
		}
		same := string(pw.Bytes()) == string(again.Bytes())
		again.Wipe()
		if same {
			secrets[FieldPassword] = pw
			return nil, nil
		}
		pw.Wipe()
		m.say("They do not match. Try again.")
	}
	return nil, models.NewAppError("userman.too_many_tries", nil)
}

// updateKey asks for the key file and certificate, and the passphrase when
// the key is locked and it is stored.
func (m *Manager) updateKey(ctx pkgman.Context_Context, a *Account, store bool, key models.Secret, name string, secrets map[string]models.Secret) ([]string, error) {
	file, locked, err := m.askKeyFile(ctx, a.SSHKeyFile)
	if err != nil {
		return nil, err
	}
	sameFile := file == a.SSHKeyFile
	a.SSHKeyFile = file
	var notes []string

	var signer pkgman.SSH_Signer
	switch {
	case !locked:
		if a.Secrets[FieldKeyPassphrase] != "" {
			delete(a.Secrets, FieldKeyPassphrase)
			notes = append(notes, "Deleted the stored key passphrase: this key has none.")
		}
		if signer, err = loadSigner(file, models.Secret{}); err != nil {
			return nil, err
		}
	case !store:
		if a.Secrets[FieldKeyPassphrase] != "" {
			delete(a.Secrets, FieldKeyPassphrase)
			notes = append(notes, "Deleted the stored key passphrase (store_key_passphrase is false).")
		}
		pass, s, err := m.askPassphrase(ctx, file, false)
		if err != nil {
			return nil, err
		}
		pass.Wipe()
		signer = s
		notes = append(notes, "The key's passphrase is not stored. You will be asked for it each run.")
	default:
		keep := sameFile && a.Secrets[FieldKeyPassphrase] != ""
		pass, s, err := m.askPassphrase(ctx, file, keep)
		if err != nil {
			return nil, err
		}
		if pass.Empty() {
			old, err := Open(key, name, FieldKeyPassphrase, a.Secrets[FieldKeyPassphrase])
			if err != nil {
				return nil, err
			}
			s, err = loadSigner(file, old)
			old.Wipe()
			if err != nil {
				return nil, err
			}
		} else {
			secrets[FieldKeyPassphrase] = pass
		}
		signer = s
	}

	if a.SSHCertFile, err = m.askCert(ctx, a.SSHCertFile, signer); err != nil {
		return nil, err
	}
	return notes, nil
}

////////////////////////////////////////////////////////////////////
// Reset

// Reset makes a new key for the account and asks for every secret again.
// Nothing changes until all answers are in, so stopping it part way leaves
// the account as it was.
func (m *Manager) Reset(ctx pkgman.Context_Context, name string) (string, error) {
	name, uc, a, err := m.find(name)
	if err != nil {
		return "", err
	}
	m.say("Resetting FH user "+quoteName(name)+": new key, and its password or passphrase is asked again.",
		"Nothing changes until it finishes, and nothing changes on the actual servers.")

	secrets := map[string]models.Secret{}
	defer wipeAll(secrets)
	var notes []string
	if needsPassword(a.Auth) {
		if secrets[FieldPassword], err = m.askNewSecret(ctx, "Password", false); err != nil {
			return "", err
		}
	}
	if needsKey(a.Auth) && a.SSHKeyFile != "" {
		locked, err := keyNeedsPassphrase(a.SSHKeyFile)
		if err != nil {
			return "", err
		}
		if locked && uc.Settings.StoreKeyPassphrase {
			if secrets[FieldKeyPassphrase], _, err = m.askPassphrase(ctx, a.SSHKeyFile, false); err != nil {
				return "", err
			}
		}
	}

	// All answers are in. From here on nothing asks, so Ctrl-C cannot stop it.
	key, err := GenerateKey()
	if err != nil {
		return "", err
	}
	defer key.Wipe()
	a.Secrets = map[string]string{}
	if err := sealAll(key, name, secrets, a.Secrets); err != nil {
		return "", err
	}
	a.KeyCreated = stamp()

	if err := m.Store.savePending(name, key); err != nil {
		return "", err
	}
	uc.Accounts[name] = a
	if err := m.Store.Save(uc); err != nil {
		m.Store.removePending(name)
		return "", err
	}
	if err := m.Store.promotePending(name); err != nil {
		return "", err
	}
	m.forgetVerified(name)
	m.say("")
	return joinLines(append(notes, "Reset FH user "+quoteName(name)+".")), nil
}

////////////////////////////////////////////////////////////////////
// Remove, default, list

// Remove deletes the account, its key and its verification entry. When it
// was the default, another account can be picked.
func (m *Manager) Remove(ctx pkgman.Context_Context, name string) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	name, uc, a, err := m.find(name)
	if err != nil {
		return "", err
	}
	yes, err := m.Ask.AskYesNo(ctx, "Remove FH user "+quoteName(name)+"? SSH account "+quoteName(a.SSHUsername)+
		" on the actual servers is not touched. (y/n)")
	if err != nil {
		return "", err
	}
	if yes && uc.Settings.DefaultAccount == name {
		yes, err = m.Ask.AskYesNo(ctx, "This removes your default FH user "+quoteName(name)+". Are you sure? (y/n)")
		if err != nil {
			return "", err
		}
	}
	if !yes {
		m.say("")
		return "Kept FH user " + quoteName(name) + ".", nil
	}
	delete(uc.Accounts, name)

	msg := "Removed FH user " + quoteName(name) + "."
	if uc.Settings.DefaultAccount == name {
		uc.Settings.DefaultAccount = ""
		if len(uc.Accounts) > 0 {
			m.say("")
			pick, err := m.askDefault(ctx, uc)
			if err != nil {
				return "", err
			}
			uc.Settings.DefaultAccount = pick
		}
		if uc.Settings.DefaultAccount == "" {
			msg += " No default now. Set one with: fh user-default <name>"
		} else {
			msg += " The default is now " + quoteName(uc.Settings.DefaultAccount) + "."
		}
	}
	if err := m.Store.Save(uc); err != nil {
		return "", err
	}
	m.Store.removePending(name)
	if err := m.Store.RemoveKey(name); err != nil {
		return "", err
	}
	m.forgetVerified(name)
	m.say("")
	return msg, nil
}

// RemoveAll deletes every FH user, with their keys and verification entries,
// after asking twice. The SSH accounts on the servers are not touched.
func (m *Manager) RemoveAll(ctx pkgman.Context_Context) (string, error) {
	uc, err := m.Store.Load()
	if err != nil {
		return "", err
	}
	if len(uc.Accounts) == 0 {
		return "", models.NewAppError("userman.no_accounts", nil)
	}
	names := accountNames(uc)
	m.say("FH users: "+quoteNames(names),
		"Their SSH accounts on the actual servers are not touched.")
	yes, err := m.Ask.AskYesNo(ctx, "Remove all of these FH users and their stored logins? (y/n)")
	if err != nil {
		return "", err
	}
	if yes {
		if yes, err = m.Ask.AskYesNo(ctx, "Are you sure? This cannot be undone. (y/n)"); err != nil {
			return "", err
		}
	}
	if !yes {
		m.say("")
		return "Kept all FH users.", nil
	}

	uc.Accounts = map[string]Account{}
	uc.Settings.DefaultAccount = ""
	if err := m.Store.Save(uc); err != nil {
		return "", err
	}
	for _, name := range names {
		m.Store.removePending(name)
		if err := m.Store.RemoveKey(name); err != nil {
			return "", err
		}
		m.forgetVerified(name)
	}
	m.say("")
	return "Removed all FH users: " + quoteNames(names) + ". Set one up with: fh init", nil
}

func (m *Manager) askDefault(ctx pkgman.Context_Context, uc *UserConf) (string, error) {
	m.say("FH users: " + quoteNames(accountNames(uc)))
	for i := 0; i < tries; i++ {
		answer, err := m.askLine(ctx, "New default FH user (Enter = none):")
		if err != nil || answer == "" {
			return "", err
		}
		if saved(uc, answer) {
			return answer, nil
		}
		m.say("No FH user " + quoteName(answer) + ".")
	}
	return "", models.NewAppError("userman.too_many_tries", nil)
}

// SetDefault makes a saved account the default.
func (m *Manager) SetDefault(name string) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	name, uc, _, err := m.find(name)
	if err != nil {
		return "", err
	}
	uc.Settings.DefaultAccount = name
	if err := m.Store.Save(uc); err != nil {
		return "", err
	}
	return "The default FH user is now " + quoteName(name) + ".", nil
}

// List shows each account. It never shows a secret, only which ones are
// stored.
func (m *Manager) List() (string, error) {
	uc, err := m.Store.Load()
	if err != nil {
		return "", err
	}
	if len(uc.Accounts) == 0 {
		return "", models.NewAppError("userman.no_accounts", nil)
	}
	var b pkgman.Strings_Builder
	w := pkgman.Text_tabwriter_NewWriter(&b, 0, 0, 3, ' ', 0)
	pkgman.Fmt_Fprintln(w, "FH-USER\tSSH-ACCOUNT\tSIGN-IN MODE\tSTORED\tKEY AGE")
	for _, name := range accountNames(uc) {
		a := uc.Accounts[name]
		label := name
		if name == uc.Settings.DefaultAccount {
			label += " (default)"
		}
		var stored []string
		for _, f := range []string{FieldPassword, FieldKeyPassphrase} {
			if a.Secrets[f] != "" {
				stored = append(stored, pkgman.Strings_ReplaceAll(f, "_", " "))
			}
		}
		if len(stored) == 0 {
			stored = []string{"-"}
		}
		pkgman.Fmt_Fprintln(w, label+"\t"+a.SSHUsername+"\t"+string(a.Auth)+"\t"+pkgman.Strings_Join(stored, ", ")+"\t"+age(a.KeyCreated))
	}
	w.Flush()
	if d := uc.Settings.DefaultAccount; d != "" && !saved(uc, d) {
		b.WriteString("\nDefault FH user " + quoteName(d) + " is not set up. Set one with: fh user-default <name>\n")
	}
	return pkgman.Strings_TrimRight(b.String(), "\n"), nil
}

// quoteNames lists names in quotes: "a", "b".
func quoteNames(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = quoteName(n)
	}
	return pkgman.Strings_Join(q, ", ")
}

func accountNames(uc *UserConf) []string {
	names := make([]string, 0, len(uc.Accounts))
	for n := range uc.Accounts {
		names = append(names, n)
	}
	pkgman.Sort_Strings(names)
	return names
}

// age says how long ago t was, in whole days.
func age(t pkgman.Time_Time) string {
	if t.IsZero() {
		return "-"
	}
	days := int(pkgman.Time_Since(t).Hours() / 24)
	switch days {
	case 0:
		return "today"
	case 1:
		return "1 day"
	}
	return pkgman.Strconv_Itoa(days) + " days"
}

func joinLines(lines []string) string {
	return pkgman.Strings_Join(lines, "\n")
}
