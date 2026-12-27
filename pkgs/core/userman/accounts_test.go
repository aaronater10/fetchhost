package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// addPassword adds a password FH user through Add.
func (m *testManager) addPassword(t *testing.T, name, pass string) string {
	t.Helper()
	m.answer("", "password", pass, pass)
	out, err := m.Add(ctx(), name)
	if err != nil {
		t.Fatalf("Add %s: %v", name, err)
	}
	return out
}

// opened opens one stored secret with the account's current key.
func (m *testManager) opened(t *testing.T, name, field string) string {
	t.Helper()
	uc := m.load(t)
	key, err := m.Store.LoadKey(name)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(key, name, field, uc.Accounts[name].Secrets[field])
	if err != nil {
		t.Fatalf("open %s %s: %v", name, field, err)
	}
	return string(s.Bytes())
}

func TestAdd(t *testing.T) {
	m := newManager(t)
	out := m.addPassword(t, "alice", alicePass)
	if out != `Added FH user "alice" (SSH username "alice"). It is the default.` {
		t.Errorf("got %q", out)
	}
	uc := m.load(t)
	a := uc.Accounts["alice"]
	if uc.Settings.DefaultAccount != "alice" || a.Auth != models.AuthPassword || a.SSHUsername != "alice" || a.Created.IsZero() {
		t.Errorf("saved %+v", a)
	}
	if m.opened(t, "alice", FieldPassword) != alicePass {
		t.Error("password not sealed")
	}
	if p := perm(t, m.Store.keyPath("alice")); p != 0o400 {
		t.Errorf("key mode %o", p)
	}
	if !pkgman.Strings_Contains(m.out.String(), "dedicated SSH service account") {
		t.Error("no service account advice")
	}

	// A second one is not the default.
	m.answer("svc-fetch", "both", bobPass, "typo", bobPass, bobPass, "!stop")
	if _, err := m.Add(ctx(), "bob"); err != errStopped {
		t.Fatalf("stopped at the key file: %v", err)
	}
	if _, ok := m.load(t).Accounts["bob"]; ok || exists(m.Store.keyPath("bob")) {
		t.Error("a stopped add saved something")
	}
	if !pkgman.Strings_Contains(m.out.String(), "They do not match. Try again.") {
		t.Error("no mismatch note")
	}
	m.answer("svc-fetch", "password", bobPass, bobPass)
	if out, err := m.Add(ctx(), "bob"); err != nil || pkgman.Strings_Contains(out, "default") {
		t.Errorf("bob: %q %v", out, err)
	}
	if m.load(t).Accounts["bob"].SSHUsername != "svc-fetch" {
		t.Error("ssh username")
	}

	_, err := m.Add(ctx(), "alice")
	wantID(t, err, "userman.account_exists")
	_, err = m.Add(ctx(), "-x")
	wantID(t, err, "userman.account_name_bad")
	noSecrets(t, "the screen", m.out.String())
	noSecrets(t, "user.conf", readText(t, m.Store.ConfFile))
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := pkgman.OS_ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAddKey(t *testing.T) {
	m := newManager(t)
	dir := t.TempDir()
	locked, signer := sshKey(t, dir, "id", keyPass)
	cert := sshCert(t, dir, "id-cert.pub", signer.PublicKey(), pkgman.SSH_UserCert, forever)

	m.answer("svc-fetch", "key", locked, keyPass, cert)
	if _, err := m.Add(ctx(), "alice"); err != nil {
		t.Fatal(err)
	}
	a := m.load(t).Accounts["alice"]
	if a.SSHKeyFile != locked || a.SSHCertFile != cert || a.Secrets[FieldPassword] != "" {
		t.Errorf("saved %+v", a)
	}
	if m.opened(t, "alice", FieldKeyPassphrase) != keyPass {
		t.Error("passphrase not stored")
	}

	// With store_key_passphrase false, the passphrase is checked, not kept.
	uc := m.load(t)
	uc.Settings.StoreKeyPassphrase = false
	m.Store.Save(uc)
	m.answer("", "key", locked, keyPass, "")
	out, err := m.Add(ctx(), "bob")
	if err != nil || !pkgman.Strings_Contains(out, "is not stored (store_key_passphrase is false)") {
		t.Errorf("got %q %v", out, err)
	}
	if b := m.load(t).Accounts["bob"]; len(b.Secrets) != 0 {
		t.Errorf("secrets kept: %v", b.Secrets)
	}
	noSecrets(t, "the screen", m.out.String()+out)
}

func TestUpdate(t *testing.T) {
	m := newManager(t)
	m.addPassword(t, "alice", alicePass)
	before := m.load(t).Accounts["alice"]

	// Enter keeps everything.
	m.answer("", "", "")
	if out, err := m.Update(ctx(), ""); err != nil || out != `Updated FH user "alice".` {
		t.Fatalf("%q %v", out, err)
	}
	after := m.load(t).Accounts["alice"]
	if after.Secrets[FieldPassword] != before.Secrets[FieldPassword] || after.SSHUsername != "alice" {
		t.Error("Enter changed something")
	}

	// Only the password changes.
	m.answer("", "", newPass, newPass)
	if _, err := m.Update(ctx(), "alice"); err != nil {
		t.Fatal(err)
	}
	if m.opened(t, "alice", FieldPassword) != newPass || m.load(t).Accounts["alice"].SSHUsername != "alice" {
		t.Error("password update")
	}

	// Only the SSH username changes.
	m.answer("svc-fetch", "", "")
	m.Update(ctx(), "alice")
	if a := m.load(t).Accounts["alice"]; a.SSHUsername != "svc-fetch" || m.opened(t, "alice", FieldPassword) != newPass {
		t.Error("username update")
	}

	// r clears the stored password.
	m.answer("", "", "r")
	out, err := m.Update(ctx(), "alice")
	if err != nil || !pkgman.Strings_Contains(out, "Cleared the stored password") || m.load(t).Accounts["alice"].Secrets[FieldPassword] != "" {
		t.Errorf("clear: %q %v", out, err)
	}
	// With none stored, Enter skips it.
	m.answer("", "", "")
	if out, err := m.Update(ctx(), "alice"); err != nil || !pkgman.Strings_Contains(out, "No password stored") {
		t.Errorf("skip: %q %v", out, err)
	}

	// A stopped update changes nothing.
	m.addPassword(t, "bob", bobPass)
	saved := readText(t, m.Store.ConfFile)
	m.answer("svc-other", "", newPass, "!stop")
	if _, err := m.Update(ctx(), "bob"); err != errStopped {
		t.Fatalf("%v", err)
	}
	if readText(t, m.Store.ConfFile) != saved {
		t.Error("a stopped update saved")
	}

	_, err = m.Update(ctx(), "carol")
	wantID(t, err, "argman.account_unknown")
	noSecrets(t, "the screen", m.out.String())
}

func TestUpdateMode(t *testing.T) {
	m := newManager(t)
	dir := t.TempDir()
	plain, _ := sshKey(t, dir, "plain", "")
	locked, _ := sshKey(t, dir, "locked", keyPass)
	m.addPassword(t, "alice", alicePass)

	// password to key: the password is deleted.
	m.answer("", "key", plain, "")
	out, err := m.Update(ctx(), "alice")
	a := m.load(t).Accounts["alice"]
	if err != nil || a.Auth != models.AuthKey || a.SSHKeyFile != plain || a.Secrets[FieldPassword] != "" ||
		!pkgman.Strings_Contains(out, "Deleted the stored password") {
		t.Fatalf("to key: %q %v %+v", out, err, a)
	}

	// A locked key: the passphrase is stored; Enter on the same file keeps it.
	m.answer("", "", locked, keyPass, "")
	if _, err := m.Update(ctx(), "alice"); err != nil || m.opened(t, "alice", FieldKeyPassphrase) != keyPass {
		t.Fatalf("locked: %v", err)
	}
	m.answer("", "", "", "", "")
	if _, err := m.Update(ctx(), "alice"); err != nil || m.opened(t, "alice", FieldKeyPassphrase) != keyPass {
		t.Fatalf("keep passphrase: %v", err)
	}
	// Back to an unlocked key: the passphrase goes.
	m.answer("", "", plain, "")
	if out, _ := m.Update(ctx(), "alice"); !pkgman.Strings_Contains(out, "this key has none") {
		t.Errorf("unlocked: %q", out)
	}

	// key to password: the key settings go.
	m.answer("", "password", alicePass, alicePass)
	out, err = m.Update(ctx(), "alice")
	a = m.load(t).Accounts["alice"]
	if err != nil || a.SSHKeyFile != "" || !pkgman.Strings_Contains(out, "Removed the key and certificate file settings") {
		t.Errorf("to password: %q %v", out, err)
	}

	// store_key_passphrase false: a stored passphrase is deleted.
	m.answer("", "both", "", locked, keyPass, "")
	m.Update(ctx(), "alice")
	uc := m.load(t)
	uc.Settings.StoreKeyPassphrase = false
	m.Store.Save(uc)
	m.answer("", "", "", "", keyPass, "")
	out, err = m.Update(ctx(), "alice")
	if err != nil || m.load(t).Accounts["alice"].Secrets[FieldKeyPassphrase] != "" || !pkgman.Strings_Contains(out, "store_key_passphrase is false") {
		t.Errorf("not stored: %q %v", out, err)
	}
	noSecrets(t, "the screen", m.out.String())
}

func TestReset(t *testing.T) {
	m := newManager(t)
	m.addPassword(t, "alice", alicePass)
	oldKey, _ := m.Store.LoadKey("alice")
	oldBlob := m.load(t).Accounts["alice"].Secrets[FieldPassword]
	m.saveVerified(map[string]verifyEntry{"alice": {SecretSHA256: "x", Checked: stamp()}})

	// Stopped part way, in each question: the old key and secrets still work.
	for _, script := range [][]string{{"!stop"}, {newPass, "!stop"}, {newPass, "typo", "!stop"}} {
		m.answer(script...)
		if _, err := m.Reset(ctx(), "alice"); err != errStopped {
			t.Fatalf("%v: %v", script, err)
		}
		key, _ := m.Store.LoadKey("alice")
		if string(key.Bytes()) != string(oldKey.Bytes()) || m.opened(t, "alice", FieldPassword) != alicePass ||
			exists(m.Store.pendingPath("alice")) {
			t.Fatalf("%v: the old login does not work", script)
		}
	}

	m.answer(newPass, newPass)
	out, err := m.Reset(ctx(), "alice")
	if err != nil || out != `Reset FH user "alice".` {
		t.Fatalf("%q %v", out, err)
	}
	newKey, _ := m.Store.LoadKey("alice")
	if string(newKey.Bytes()) == string(oldKey.Bytes()) || m.opened(t, "alice", FieldPassword) != newPass {
		t.Error("no new key or secret")
	}
	if opens(newKey, "alice", FieldPassword, oldBlob) || exists(m.Store.pendingPath("alice")) {
		t.Error("the old blob opens or the pending key is left")
	}
	if _, ok := m.loadVerified()["alice"]; ok {
		t.Error("the login check was kept")
	}
	noSecrets(t, "the screen", m.out.String())
}

func TestResetKey(t *testing.T) {
	m := newManager(t)
	locked, _ := sshKey(t, t.TempDir(), "id", keyPass)
	m.answer("", "both", alicePass, alicePass, locked, keyPass, "")
	if _, err := m.Add(ctx(), "alice"); err != nil {
		t.Fatal(err)
	}
	m.answer(newPass, newPass, otherPhase, keyPass)
	if _, err := m.Reset(ctx(), "alice"); err != nil {
		t.Fatal(err)
	}
	if m.opened(t, "alice", FieldPassword) != newPass || m.opened(t, "alice", FieldKeyPassphrase) != keyPass {
		t.Error("secrets after reset")
	}
	// A key file that went missing stops the reset before anything changes.
	pkgman.OS_Remove(locked)
	m.answer(newPass, newPass)
	_, err := m.Reset(ctx(), "alice")
	wantID(t, err, "userman.key_file_missing")
	if m.opened(t, "alice", FieldPassword) != newPass {
		t.Error("the login changed")
	}
}

func TestRemove(t *testing.T) {
	m := newManager(t)
	m.addPassword(t, "alice", alicePass)
	m.addPassword(t, "bob", bobPass)
	m.addPassword(t, "carol", bobPass)
	m.saveVerified(map[string]verifyEntry{"bob": {SecretSHA256: "x"}, "alice": {SecretSHA256: "y"}})

	m.answer("n")
	out, err := m.Remove(ctx(), "bob")
	if err != nil || out != `Kept FH user "bob".` || !exists(m.Store.keyPath("bob")) || len(m.load(t).Accounts) != 3 {
		t.Fatalf("n: %q %v", out, err)
	}
	if q := m.ask.asked[0]; !pkgman.Strings_Contains(q, `SSH account "bob" on the actual servers is not touched`) {
		t.Errorf("question %q", q)
	}

	m.answer("y")
	out, err = m.Remove(ctx(), "bob")
	if err != nil || out != `Removed FH user "bob".` || exists(m.Store.keyPath("bob")) || len(m.ask.asked) != 1 {
		t.Fatalf("y: %q %v %v", out, err, m.ask.asked)
	}
	if _, ok := m.load(t).Accounts["bob"]; ok {
		t.Error("still saved")
	}
	if _, ok := m.loadVerified()["bob"]; ok {
		t.Error("login check kept")
	}

	// The default asks twice, then for a new default.
	m.answer("y", "n")
	if out, _ := m.Remove(ctx(), "alice"); out != `Kept FH user "alice".` {
		t.Errorf("second n: %q", out)
	}
	m.answer("y", "y", "dave", "carol")
	out, err = m.Remove(ctx(), "alice")
	if err != nil || out != `Removed FH user "alice". The default is now "carol".` || m.load(t).Settings.DefaultAccount != "carol" {
		t.Fatalf("default: %q %v", out, err)
	}
	if !pkgman.Strings_Contains(m.out.String(), `No FH user "dave".`) {
		t.Error("no note for an unknown default")
	}

	m.addPassword(t, "erin", bobPass)
	m.answer("y", "y", "")
	out, _ = m.Remove(ctx(), "carol")
	if out != `Removed FH user "carol". No default now. Set one with: fh user-default <name>` || m.load(t).Settings.DefaultAccount != "" {
		t.Errorf("no new default: %q", out)
	}
	_, err = m.Remove(ctx(), "a b")
	wantID(t, err, "userman.account_name_bad")
	_, err = m.Remove(ctx(), "carol")
	wantID(t, err, "argman.account_unknown")
	m.answer("!stop")
	if _, err := m.Remove(ctx(), "erin"); err != errStopped || !exists(m.Store.keyPath("erin")) {
		t.Errorf("stopped: %v", err)
	}
}

func TestRemoveAll(t *testing.T) {
	m := newManager(t)
	_, err := m.RemoveAll(ctx())
	wantID(t, err, "userman.no_accounts")
	m.addPassword(t, "alice", alicePass)
	m.addPassword(t, "bob", bobPass)
	for _, script := range [][]string{{"n"}, {"y", "n"}} {
		m.answer(script...)
		if out, err := m.RemoveAll(ctx()); err != nil || out != "Kept all FH users." || len(m.load(t).Accounts) != 2 {
			t.Errorf("%v: %q %v", script, out, err)
		}
	}
	m.answer("y", "y")
	out, err := m.RemoveAll(ctx())
	if err != nil || out != `Removed all FH users: "alice", "bob". Set one up with: fh init` {
		t.Fatalf("%q %v", out, err)
	}
	uc := m.load(t)
	if len(uc.Accounts) != 0 || uc.Settings.DefaultAccount != "" || exists(m.Store.keyPath("alice")) || exists(m.Store.keyPath("bob")) {
		t.Error("something left")
	}
	if !pkgman.Strings_Contains(m.out.String(), "Their SSH accounts on the actual servers are not touched.") {
		t.Error("no note about the SSH accounts")
	}
}

func TestSetDefaultAndList(t *testing.T) {
	m := newManager(t)
	_, err := m.List()
	wantID(t, err, "userman.no_accounts")
	_, err = m.SetDefault("alice")
	wantID(t, err, "userman.no_accounts")

	dir := t.TempDir()
	plain, _ := sshKey(t, dir, "plain", "")
	m.addPassword(t, "alice", alicePass)
	m.answer("svc-fetch", "key", plain, "")
	m.Add(ctx(), "bob")
	uc := m.load(t)
	a := uc.Accounts["alice"]
	a.KeyCreated = pkgman.Time_Now().Add(-49 * pkgman.Time_Hour)
	uc.Accounts["alice"] = a
	m.Store.Save(uc)

	_, err = m.SetDefault("carol")
	wantID(t, err, "argman.account_unknown")
	_, err = m.SetDefault(".x")
	wantID(t, err, "userman.account_name_bad")
	if out, err := m.SetDefault("bob"); err != nil || out != `The default FH user is now "bob".` || m.load(t).Settings.DefaultAccount != "bob" {
		t.Errorf("%q %v", out, err)
	}

	out, err := m.List()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"FH-USER SSH-ACCOUNT SIGN-IN MODE STORED KEY AGE",
		"alice alice password password 2 days",
		"bob (default) svc-fetch key - today",
	}
	if got := fields(out); pkgman.Strings_Join(got, "\n") != pkgman.Strings_Join(want, "\n") {
		t.Errorf("got:\n%s", out)
	}
	noSecrets(t, "the list", out)

	uc = m.load(t)
	uc.Settings.DefaultAccount = "carol"
	m.Store.Save(uc)
	if out, _ := m.List(); !pkgman.Strings_HasSuffix(out, `Default FH user "carol" is not set up. Set one with: fh user-default <name>`) {
		t.Errorf("missing default: %q", out)
	}
}

// fields squeezes the spaces of each line.
func fields(text string) []string {
	var out []string
	for _, l := range pkgman.Strings_Split(text, "\n") {
		out = append(out, pkgman.Strings_Join(pkgman.Strings_Fields(l), " "))
	}
	return out
}

func TestAge(t *testing.T) {
	now := pkgman.Time_Now()
	for d, want := range map[pkgman.Time_Duration]string{0: "today", 23 * pkgman.Time_Hour: "today", 25 * pkgman.Time_Hour: "1 day", 24 * 9 * pkgman.Time_Hour: "9 days"} {
		if got := age(now.Add(-d)); got != want {
			t.Errorf("%v: %q", d, got)
		}
	}
	if age(pkgman.Time_Time{}) != "-" {
		t.Error("zero time")
	}
}

func TestFindDefault(t *testing.T) {
	m := newManager(t)
	m.addPassword(t, "alice", alicePass)
	uc := m.load(t)
	uc.Settings.DefaultAccount = ""
	m.Store.Save(uc)
	_, err := m.Update(ctx(), "")
	wantID(t, err, "userman.no_default")
	// A broken user.conf stops every command.
	writeFile(t, m.Store.ConfFile, "{", 0o600)
	for _, err := range []error{
		func() error { _, err := m.List(); return err }(),
		func() error { _, err := m.Add(ctx(), "bob"); return err }(),
		func() error { _, err := m.RemoveAll(ctx()); return err }(),
		func() error { _, err := m.Reset(ctx(), "alice"); return err }(),
	} {
		wantID(t, err, "userman.conf_invalid")
	}
}

func TestAddExpiredCert(t *testing.T) {
	m := newManager(t)
	m.Clock = fixedClock{testNow}
	dir := t.TempDir()
	keyFile, signer := sshKey(t, dir, "id", "")
	old := sshCertAt(t, dir, "old-cert.pub", signer.PublicKey(), pkgman.SSH_UserCert, 0, unix(-60))
	soon := sshCertAt(t, dir, "soon-cert.pub", signer.PublicKey(), pkgman.SSH_UserCert, unix(60), forever)

	m.answer("", "key", keyFile, old, soon, old)
	_, err := m.Add(ctx(), "alice")
	wantID(t, err, "userman.too_many_tries")
	if exists(m.Store.ConfFile) || exists(m.Store.keyPath("alice")) {
		t.Error("something was saved")
	}
	screen := m.out.String()
	if !pkgman.Strings_Contains(screen, "it expired on "+certDate(unix(-60))) ||
		!pkgman.Strings_Contains(screen, "it is not valid until "+certDate(unix(60))) {
		t.Errorf("screen:\n%s", screen)
	}

	// A refused one, then a good one: saved as usual.
	good := sshCertAt(t, dir, "good-cert.pub", signer.PublicKey(), pkgman.SSH_UserCert, unix(-60), unix(3600))
	m.answer("", "key", keyFile, old, good)
	if _, err := m.Add(ctx(), "alice"); err != nil || m.load(t).Accounts["alice"].SSHCertFile != good {
		t.Fatalf("good: %v", err)
	}
}

func TestUpdateExpiredCert(t *testing.T) {
	m := newManager(t)
	m.Clock = fixedClock{testNow}
	dir := t.TempDir()
	keyFile, signer := sshKey(t, dir, "id", "")
	cert := sshCertAt(t, dir, "cert.pub", signer.PublicKey(), pkgman.SSH_UserCert, 0, unix(3600))
	m.answer("", "key", keyFile, cert)
	if _, err := m.Add(ctx(), "alice"); err != nil {
		t.Fatal(err)
	}
	saved := readText(t, m.Store.ConfFile)

	// Two hours later the kept certificate has expired.
	m.Clock = fixedClock{testNow.Add(2 * pkgman.Time_Hour)}
	m.answer("", "", "", "", "", "")
	_, err := m.Update(ctx(), "alice")
	wantID(t, err, "userman.too_many_tries")
	if readText(t, m.Store.ConfFile) != saved {
		t.Error("user.conf changed")
	}
	// r drops the certificate instead.
	m.answer("", "", "", "r")
	if _, err := m.Update(ctx(), "alice"); err != nil || m.load(t).Accounts["alice"].SSHCertFile != "" {
		t.Errorf("drop: %v", err)
	}
}
