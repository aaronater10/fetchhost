package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestResolve(t *testing.T) {
	m := newManager(t)
	uc := m.Store.Defaults()
	uc.Settings.DefaultAccount = "alice"
	m.addAccount(t, uc, "alice", Account{SSHUsername: "svc-fetch", Auth: models.AuthPassword}, map[string]string{FieldPassword: alicePass})
	m.addAccount(t, uc, "bob", Account{Auth: models.AuthPassword}, map[string]string{FieldPassword: bobPass})

	targets := []models.Target{{Host: "web1"}, {Account: "bob", Host: "web2"}, {Account: "alice", Host: "web3"}, {Host: "web4"}}
	res, err := m.Resolve(ctx(), uc, targets)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Creds) != 2 || res.Default != "alice" {
		t.Fatalf("creds for %v", res.names())
	}
	a := res.For(targets[0])
	if a.Account != "alice" || a.SSHUsername != "svc-fetch" || string(a.Password.Bytes()) != alicePass || a.AuthMode != models.AuthPassword {
		t.Errorf("alice: %+v", a)
	}
	b := res.For(targets[1])
	if b.SSHUsername != "bob" || string(b.Password.Bytes()) != bobPass {
		t.Errorf("bob: %+v", b)
	}
	if res.AccountOf(targets[3]) != "alice" || res.AccountOf(targets[1]) != "bob" {
		t.Error("AccountOf")
	}
	if len(m.ask.asked) != 0 {
		t.Errorf("asked %v", m.ask.asked)
	}

	// Wipe zeroes the secrets in place and forgets them.
	held := a.Password.Bytes()
	res.Wipe()
	if len(res.Creds) != 0 || string(held) != string(make([]byte, len(held))) {
		t.Error("Wipe left secrets")
	}
}

func TestResolveRefused(t *testing.T) {
	m := newManager(t)
	uc := m.Store.Defaults()
	m.addAccount(t, uc, "alice", Account{Auth: models.AuthPassword}, map[string]string{FieldPassword: alicePass})

	_, err := m.Resolve(ctx(), uc, []models.Target{{Host: "web1"}})
	wantID(t, err, "userman.no_default")

	uc.Settings.DefaultAccount = "carol"
	_, err = m.Resolve(ctx(), uc, []models.Target{{Host: "web1"}})
	if e := asAppError(t, err); e.ID != "userman.default_missing" || e.Args["account"] != "carol" {
		t.Errorf("got %s %v", e.ID, e.Args)
	}

	for typed, shown := range map[string]string{"carol": "carol", "Alice": "Alice", "a b": "a b", "-x": "-x"} {
		_, err = m.Resolve(ctx(), uc, []models.Target{{Account: "alice", Host: "web1"}, {Account: typed, Host: "web2"}})
		if e := asAppError(t, err); e.ID != "argman.account_unknown" || e.Args["account"] != shown {
			t.Errorf("%q: got %s %v", typed, e.ID, e.Args)
		}
	}

	pkgman.OS_Remove(m.Store.keyPath("alice"))
	_, err = m.Resolve(ctx(), uc, []models.Target{{Account: "alice", Host: "web1"}})
	wantID(t, err, "userman.key_missing")

	uc.Accounts["k"] = Account{Auth: models.AuthKey}
	_, err = m.Resolve(ctx(), uc, []models.Target{{Account: "k", Host: "web1"}})
	wantID(t, err, "userman.key_file_unset")
}

func TestResolveMissingPassword(t *testing.T) {
	m := newManager(t, "!stop")
	uc := m.Store.Defaults()
	uc.Settings.DefaultAccount = "alice"
	m.addAccount(t, uc, "alice", Account{Auth: models.AuthPassword}, nil)
	target := []models.Target{{Host: "web1"}}

	_, err := m.Resolve(ctx(), uc, target)
	if err != errStopped {
		t.Fatalf("stopped question: %v", err)
	}
	if m.load(t).Accounts["alice"].Secrets[FieldPassword] != "" {
		t.Error("saved after a stopped question")
	}

	// A password that is missing is asked for once and stored.
	m.answer(alicePass)
	res, err := m.Resolve(ctx(), uc, target)
	if err != nil || string(res.For(target[0]).Password.Bytes()) != alicePass {
		t.Fatalf("%v", err)
	}
	if !pkgman.Strings_Contains(m.out.String(), `FH user "alice" has no stored password.`) {
		t.Errorf("screen %q", m.out.String())
	}
	m.answer()
	res, err = m.Resolve(ctx(), m.load(t), target)
	if err != nil || string(res.For(target[0]).Password.Bytes()) != alicePass || len(m.ask.asked) != 0 {
		t.Errorf("not stored: %v %v", err, m.ask.asked)
	}
	data, _ := pkgman.OS_ReadFile(m.Store.ConfFile)
	noSecrets(t, "user.conf", string(data))
	noSecrets(t, "the screen", m.out.String())
}

func TestResolveKeys(t *testing.T) {
	m := newManager(t)
	dir := t.TempDir()
	plain, _ := sshKey(t, dir, "plain", "")
	locked, _ := sshKey(t, dir, "locked", keyPass)
	uc := m.Store.Defaults()
	m.addAccount(t, uc, "open", Account{Auth: models.AuthKey, SSHKeyFile: plain, SSHCertFile: "/c"}, nil)
	m.addAccount(t, uc, "kept", Account{Auth: models.AuthKey, SSHKeyFile: locked}, map[string]string{FieldKeyPassphrase: keyPass})
	m.addAccount(t, uc, "both", Account{Auth: models.AuthBoth, SSHKeyFile: locked}, map[string]string{FieldPassword: alicePass})

	// An unlocked key needs nothing stored, so not even the account key.
	pkgman.OS_Remove(m.Store.keyPath("open"))
	res, err := m.Resolve(ctx(), uc, []models.Target{{Account: "open", Host: "web1"}, {Account: "kept", Host: "web1"}})
	if err != nil {
		t.Fatal(err)
	}
	if c := res.Creds["open"]; c.KeyFile != plain || c.CertFile != "/c" || !c.Passphrase.Empty() || !c.Password.Empty() {
		t.Errorf("open: %+v", c)
	}
	if c := res.Creds["kept"]; string(c.Passphrase.Bytes()) != keyPass {
		t.Error("stored passphrase not opened")
	}

	// A locked key without its passphrase stored: asked (a wrong one first),
	// then stored.
	m.answer(otherPhase, keyPass)
	res, err = m.Resolve(ctx(), uc, []models.Target{{Account: "both", Host: "web1"}})
	if err != nil || string(res.Creds["both"].Passphrase.Bytes()) != keyPass || string(res.Creds["both"].Password.Bytes()) != alicePass {
		t.Fatalf("%v", err)
	}
	if m.load(t).Accounts["both"].Secrets[FieldKeyPassphrase] == "" {
		t.Error("passphrase not stored")
	}

	// With store_key_passphrase false it is asked every run and never stored.
	uc = m.load(t)
	uc.Settings.StoreKeyPassphrase = false
	delete(uc.Accounts["kept"].Secrets, FieldKeyPassphrase)
	m.Store.Save(uc)
	for i := 0; i < 2; i++ {
		m.answer(keyPass)
		res, err = m.Resolve(ctx(), uc, []models.Target{{Account: "kept", Host: "web1"}})
		if err != nil || string(res.Creds["kept"].Passphrase.Bytes()) != keyPass || len(m.ask.asked) != 1 {
			t.Fatalf("run %d: %v %v", i, err, m.ask.asked)
		}
	}
	if m.load(t).Accounts["kept"].Secrets[FieldKeyPassphrase] != "" {
		t.Error("stored though store_key_passphrase is false")
	}

	// A key file that is not a key.
	bad := pkgman.Path_filepath_Join(dir, "bad")
	writeFile(t, bad, "not a key", 0o600)
	uc.Accounts["bad"] = Account{Auth: models.AuthKey, SSHKeyFile: bad}
	_, err = m.Resolve(ctx(), uc, []models.Target{{Account: "bad", Host: "web1"}})
	wantID(t, err, "userman.key_file_bad")
}

func TestCopies(t *testing.T) {
	s := secret(alicePass)
	c := copySecret(s)
	s.Wipe()
	if string(c.Bytes()) != alicePass {
		t.Error("copySecret shares memory")
	}
	a := Account{SSHUsername: "alice", Secrets: map[string]string{FieldPassword: "p"}}
	b := cloneAccount(a)
	b.Secrets[FieldKeyPassphrase] = "k"
	b.Secrets[FieldPassword] = "q"
	if len(a.Secrets) != 1 || a.Secrets[FieldPassword] != "p" || b.SSHUsername != "alice" {
		t.Error("cloneAccount shares secrets")
	}
	if n := cloneAccount(Account{}); n.Secrets == nil {
		t.Error("nil secrets not made")
	}
}
