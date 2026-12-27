package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestLoginHash(t *testing.T) {
	dir := t.TempDir()
	keyFile, _ := sshKey(t, dir, "k", "")
	a := Account{Auth: models.AuthPassword, SSHKeyFile: keyFile, Secrets: map[string]string{FieldPassword: "blob1"}}
	h1, err := loginHash(a)
	if h2, _ := loginHash(cloneAccount(a)); err != nil || h1 != h2 {
		t.Fatal("the same login hashes differently")
	}
	changed := func(f func(a *Account)) string {
		b := cloneAccount(a)
		f(&b)
		h, err := loginHash(b)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	if changed(func(b *Account) { b.Secrets[FieldPassword] = "blob2" }) == h1 {
		t.Error("new password, same hash")
	}
	if changed(func(b *Account) { b.Secrets[FieldKeyPassphrase] = "x" }) == h1 {
		t.Error("new passphrase, same hash")
	}
	if changed(func(b *Account) { b.Auth = models.AuthBoth }) == h1 {
		t.Error("new mode, same hash")
	}
	if changed(func(b *Account) { b.SSHUsername = "other" }) != h1 {
		t.Error("the hash covers what the sign-in does not use")
	}

	// For a key account, the key and certificate contents count.
	k := Account{Auth: models.AuthKey, SSHKeyFile: keyFile}
	before, _ := loginHash(k)
	sshKey(t, dir, "k", "")
	after, _ := loginHash(k)
	if before == after {
		t.Error("new key contents, same hash")
	}
	// A password account does not read the key file.
	if h, _ := loginHash(a); h != h1 {
		t.Error("a password login changed with the key file")
	}
	k.SSHCertFile = pkgman.Path_filepath_Join(dir, "missing")
	if _, err := loginHash(k); err == nil {
		t.Error("missing certificate hashed")
	}
}

// fakeVerify answers per host and counts the calls.
type fakeVerify struct {
	status map[string]models.HostStatus
	calls  []string
}

func (f *fakeVerify) verify(_ pkgman.Context_Context, c models.Credentials, h models.Target) models.HostStatus {
	f.calls = append(f.calls, c.Account+"@"+h.Host)
	if s, ok := f.status[h.Host]; ok {
		return s
	}
	return models.StatusOK
}

func verifySetup(t *testing.T) (*testManager, *UserConf, []models.Target) {
	m := newManager(t)
	uc := m.Store.Defaults()
	uc.Settings.DefaultAccount = "alice"
	m.addAccount(t, uc, "alice", Account{SSHUsername: "svc-fetch", Auth: models.AuthPassword}, map[string]string{FieldPassword: alicePass})
	m.addAccount(t, uc, "bob", Account{Auth: models.AuthPassword}, map[string]string{FieldPassword: bobPass})
	return m, uc, []models.Target{{Host: "web1"}, {Host: "web2"}, {Account: "bob", Host: "web3"}}
}

func (m *testManager) verifyRun(t *testing.T, uc *UserConf, targets []models.Target, v *fakeVerify) error {
	t.Helper()
	res, err := m.Resolve(ctx(), uc, targets)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Wipe()
	v.calls = nil
	return m.VerifyLogins(ctx(), res, targets, v.verify)
}

func TestVerifyLogins(t *testing.T) {
	m, uc, targets := verifySetup(t)
	v := &fakeVerify{}
	if err := m.verifyRun(t, uc, targets, v); err != nil || pkgman.Strings_Join(v.calls, ",") != "alice@web1,bob@web3" {
		t.Fatalf("first run: %v %v", err, v.calls)
	}
	state := m.loadVerified()
	if len(state) != 2 || state["alice"].SecretSHA256 == "" {
		t.Fatalf("state %v", state)
	}
	if p := perm(t, m.verifyPath()); p != 0o600 {
		t.Errorf("mode %o", p)
	}
	data, _ := pkgman.OS_ReadFile(m.verifyPath())
	noSecrets(t, "verify.json", string(data))

	// Checked less than 24 hours ago: not again.
	if err := m.verifyRun(t, uc, targets, v); err != nil || len(v.calls) != 0 {
		t.Errorf("second run: %v %v", err, v.calls)
	}
	e := state["alice"]
	e.Checked = pkgman.Time_Now().Add(-23 * pkgman.Time_Hour)
	state["alice"] = e
	m.saveVerified(state)
	if m.verifyRun(t, uc, targets, v); len(v.calls) != 0 {
		t.Errorf("23 hours: %v", v.calls)
	}

	// Older than 24 hours: checked again.
	e.Checked = pkgman.Time_Now().Add(-25 * pkgman.Time_Hour)
	state["alice"] = e
	m.saveVerified(state)
	if m.verifyRun(t, uc, targets, v); pkgman.Strings_Join(v.calls, ",") != "alice@web1" {
		t.Errorf("25 hours: %v", v.calls)
	}
	if !m.loadVerified()["alice"].Checked.After(e.Checked) {
		t.Error("the new check was not saved")
	}

	// A changed login is checked again.
	key, _ := m.Store.LoadKey("bob")
	blob, _ := Seal(key, "bob", FieldPassword, secret(newPass))
	uc.Accounts["bob"].Secrets[FieldPassword] = blob
	if m.verifyRun(t, uc, targets, v); pkgman.Strings_Join(v.calls, ",") != "bob@web3" {
		t.Errorf("changed login: %v", v.calls)
	}

	// The setting's hours come from the app conf.
	m.Store.Conf.Security.PasswordVerifyHours = 1
	e.Checked = pkgman.Time_Now().Add(-2 * pkgman.Time_Hour)
	state = m.loadVerified()
	state["alice"] = e
	m.saveVerified(state)
	if m.verifyRun(t, uc, targets, v); pkgman.Strings_Join(v.calls, ",") != "alice@web1" {
		t.Errorf("1 hour setting: %v", v.calls)
	}
}

func TestVerifyFailures(t *testing.T) {
	m, uc, targets := verifySetup(t)

	// Turned off: nothing is checked.
	uc.Settings.PasswordVerification = false
	v := &fakeVerify{}
	if err := m.verifyRun(t, uc, targets, v); err != nil || len(v.calls) != 0 || exists(m.verifyPath()) {
		t.Errorf("off: %v %v", err, v.calls)
	}
	uc.Settings.PasswordVerification = true

	// A host that cannot be reached is skipped; the next one is tried.
	v = &fakeVerify{status: map[string]models.HostStatus{"web1": models.StatusConnectFailed}}
	if err := m.verifyRun(t, uc, targets, v); err != nil || pkgman.Strings_Join(v.calls, ",") != "alice@web1,alice@web2,bob@web3" {
		t.Errorf("unreachable first host: %v %v", err, v.calls)
	}
	m.forgetVerified("alice")
	if _, ok := m.loadVerified()["alice"]; ok || len(m.loadVerified()) != 1 {
		t.Error("forgetVerified")
	}
	m.forgetVerified("nobody")

	// No host answers: no error, nothing saved, checked again next run.
	v = &fakeVerify{status: map[string]models.HostStatus{"web1": models.StatusTimeout, "web2": models.StatusConnectFailed}}
	if err := m.verifyRun(t, uc, targets[:2], v); err != nil || len(v.calls) != 2 {
		t.Errorf("no answer: %v %v", err, v.calls)
	}
	if _, ok := m.loadVerified()["alice"]; ok {
		t.Error("an unchecked login was saved as good")
	}

	// A refused sign-in stops the run and is not saved.
	v = &fakeVerify{status: map[string]models.HostStatus{"web1": models.StatusAuthFailed}}
	err := m.verifyRun(t, uc, targets[:2], v)
	e := asAppError(t, err)
	if e.ID != "userman.auth_failed" || e.Args["account"] != "alice" || e.Args["user"] != "svc-fetch" || e.Args["host"] != "web1" {
		t.Errorf("got %s %v", e.ID, e.Args)
	}
	if _, ok := m.loadVerified()["alice"]; ok || len(v.calls) != 1 {
		t.Error("a refused login was saved as good")
	}

	// Ctrl-C during a check.
	stopped, cancel := pkgman.Context_WithCancel(ctx())
	res, _ := m.Resolve(ctx(), uc, targets[:1])
	verify := func(pkgman.Context_Context, models.Credentials, models.Target) models.HostStatus {
		cancel()
		return models.StatusCancelled
	}
	if err := m.VerifyLogins(stopped, res, targets[:1], verify); err != pkgman.Context_Canceled {
		t.Errorf("cancelled: %v", err)
	}

	// A damaged state file means nothing was checked yet.
	writeFile(t, m.verifyPath(), "{bad", 0o600)
	if len(m.loadVerified()) != 0 {
		t.Error("damaged state file read")
	}
}

func TestVerifyHosts(t *testing.T) {
	m, uc, targets := verifySetup(t)
	res, _ := m.Resolve(ctx(), uc, targets)
	defer res.Wipe()
	if h := m.verifyHosts("alice", res, targets); len(h) != 2 || h[1].Host != "web2" {
		t.Errorf("run hosts %v", h)
	}
	if h := m.verifyHosts("carol", res, targets); len(h) != 0 {
		t.Errorf("unused account %v", h)
	}
	m.Store.Conf.Security.VerifyHosts = []string{"check1", "check2"}
	if h := m.verifyHosts("bob", res, targets); len(h) != 2 || h[0].Host != "check1" || h[0].Account != "" {
		t.Errorf("conf hosts %v", h)
	}
	v := &fakeVerify{}
	m.verifyRun(t, uc, targets, v)
	if pkgman.Strings_Join(v.calls, ",") != "alice@check1,bob@check1" {
		t.Errorf("calls %v", v.calls)
	}
}
