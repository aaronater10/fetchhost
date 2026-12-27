package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
)

func TestKeyFiles(t *testing.T) {
	dir := t.TempDir()
	plain, plainSigner := sshKey(t, dir, "plain", "")
	locked, lockedSigner := sshKey(t, dir, "locked", keyPass)
	notKey := pkgman.Path_filepath_Join(dir, "notes")
	writeFile(t, notKey, "hello", 0o600)
	missing := pkgman.Path_filepath_Join(dir, "missing")

	if l, err := keyNeedsPassphrase(plain); err != nil || l {
		t.Errorf("plain: %v %v", l, err)
	}
	if l, err := keyNeedsPassphrase(locked); err != nil || !l {
		t.Errorf("locked: %v %v", l, err)
	}
	_, err := keyNeedsPassphrase(notKey)
	wantID(t, err, "userman.key_file_bad")
	_, err = keyNeedsPassphrase(missing)
	wantID(t, err, "userman.key_file_missing")

	same := func(s pkgman.SSH_Signer, want pkgman.SSH_Signer) bool {
		return string(s.PublicKey().Marshal()) == string(want.PublicKey().Marshal())
	}
	if s, err := loadSigner(plain, models.Secret{}); err != nil || !same(s, plainSigner) {
		t.Errorf("plain: %v", err)
	}
	if s, err := loadSigner(locked, secret(keyPass)); err != nil || !same(s, lockedSigner) {
		t.Errorf("locked: %v", err)
	}
	for _, c := range []struct {
		path, pass string
	}{{locked, otherPhase}, {locked, ""}, {notKey, ""}, {notKey, keyPass}} {
		_, err := loadSigner(c.path, secret(c.pass))
		e := asAppError(t, err)
		if e.ID != "userman.passphrase_wrong" || e.Args["path"] != c.path {
			t.Errorf("%s: %s", c.path, e.ID)
		}
		noSecrets(t, "the error", e.Error())
	}
	_, err = loadSigner(missing, models.Secret{})
	wantID(t, err, "userman.key_file_missing")
}

func TestCheckCert(t *testing.T) {
	dir := t.TempDir()
	_, signer := sshKey(t, dir, "k", "")
	_, other := sshKey(t, dir, "o", "")
	good := sshCert(t, dir, "good-cert.pub", signer.PublicKey(), pkgman.SSH_UserCert, forever)
	if err := checkCert(good, signer, pkgman.Time_Now()); err != nil {
		t.Errorf("good: %v", err)
	}
	pub := pkgman.Path_filepath_Join(dir, "k.pub")
	writeFile(t, pub, string(pkgman.SSH_MarshalAuthorizedKey(signer.PublicKey())), 0o644)
	for path, reason := range map[string]string{
		sshCert(t, dir, "other-cert.pub", other.PublicKey(), pkgman.SSH_UserCert, forever): "it was made for a different key",
		sshCert(t, dir, "host-cert.pub", signer.PublicKey(), pkgman.SSH_HostCert, forever): "it is a host certificate, not a user certificate",
		pub:                                 "it is not an OpenSSH certificate",
		pkgman.Path_filepath_Join(dir, "k"): "it is not an OpenSSH certificate",
		pkgman.Path_filepath_Join(dir, "missing"): "it could not be read",
	} {
		e := asAppError(t, checkCert(path, signer, pkgman.Time_Now()))
		if e.ID != "userman.cert_bad" || e.Args["reason"] != reason || e.Args["path"] != path {
			t.Errorf("%s: %s %v", pkgman.Path_filepath_Base(path), e.ID, e.Args)
		}
	}
}

func TestAskKeyFile(t *testing.T) {
	m := newManager(t)
	home := pkgman.OS_Getenv("HOME")
	plain, _ := sshKey(t, home, "id_plain", "")
	locked, _ := sshKey(t, home, "id_locked", keyPass)
	writeFile(t, pkgman.Path_filepath_Join(home, "notes"), "hello", 0o600)

	m.answer("id_plain", "~/notes", "~/id_locked")
	if f, l, err := m.askKeyFile(ctx(), ""); err != nil || f != locked || !l {
		t.Errorf("got %q %v %v", f, l, err)
	}
	if !pkgman.Strings_Contains(m.out.String(), "Give the full path") {
		t.Errorf("screen %q", m.out.String())
	}
	m.answer("")
	if f, l, err := m.askKeyFile(ctx(), plain); err != nil || f != plain || l || !pkgman.Strings_Contains(m.ask.asked[0], "Enter = keep") {
		t.Errorf("keep: %q %v %v", f, l, err)
	}
	m.answer("a", "b", "c")
	_, _, err := m.askKeyFile(ctx(), "")
	wantID(t, err, "userman.too_many_tries")
	m.answer("!stop")
	if _, _, err := m.askKeyFile(ctx(), ""); err != errStopped {
		t.Errorf("stopped: %v", err)
	}
}

func TestAskPassphrase(t *testing.T) {
	m := newManager(t)
	locked, _ := sshKey(t, t.TempDir(), "k", keyPass)
	m.answer(otherPhase, keyPass)
	p, s, err := m.askPassphrase(ctx(), locked, false)
	if err != nil || string(p.Bytes()) != keyPass || s == nil {
		t.Fatalf("%v", err)
	}
	if !pkgman.Strings_Contains(m.out.String(), "That passphrase does not open the key.") {
		t.Errorf("screen %q", m.out.String())
	}
	m.answer("")
	if p, s, err := m.askPassphrase(ctx(), locked, true); err != nil || !p.Empty() || s != nil {
		t.Errorf("keep: %v", err)
	}
	m.answer(otherPhase, otherPhase, otherPhase)
	_, _, err = m.askPassphrase(ctx(), locked, false)
	wantID(t, err, "userman.too_many_tries")
	noSecrets(t, "the screen", m.out.String())
}

func TestAskCert(t *testing.T) {
	m := newManager(t)
	dir := t.TempDir()
	_, signer := sshKey(t, dir, "k", "")
	_, other := sshKey(t, dir, "o", "")
	good := sshCert(t, dir, "good", signer.PublicKey(), pkgman.SSH_UserCert, forever)
	wrong := sshCert(t, dir, "wrong", other.PublicKey(), pkgman.SSH_UserCert, forever)

	for _, c := range []struct {
		current string
		script  []string
		want    string
	}{
		{"", []string{""}, ""},                   // none
		{good, []string{"r"}, ""},                // cleared
		{good, []string{""}, good},               // kept, and checked
		{"", []string{"rel", wrong, good}, good}, // relative, then wrong key, then good
		{"", []string{dir + "/./good"}, good},    // cleaned
	} {
		m.answer(c.script...)
		if got, err := m.askCert(ctx(), c.current, signer); err != nil || got != c.want {
			t.Errorf("%v: %q %v", c.script, got, err)
		}
	}
	m.answer(wrong, wrong, wrong)
	_, err := m.askCert(ctx(), "", signer)
	wantID(t, err, "userman.too_many_tries")
	// Without the key opened, the certificate is kept to be checked later.
	m.answer(wrong)
	if got, err := m.askCert(ctx(), "", nil); err != nil || got != wrong {
		t.Errorf("no signer: %q %v", got, err)
	}
	m.answer("!stop")
	if _, err := m.askCert(ctx(), "", signer); err != errStopped {
		t.Errorf("stopped: %v", err)
	}
}

func TestSayError(t *testing.T) {
	if got := sayError(pkgman.Errors_New("plain")); got != "plain" {
		t.Errorf("got %q", got)
	}
	if got := sayError(models.NewAppError("userman.too_many_tries", nil)); got == "" || pkgman.Strings_Contains(got, "userman.") {
		t.Errorf("got %q", got)
	}
}

func TestCertDates(t *testing.T) {
	dir := t.TempDir()
	_, signer := sshKey(t, dir, "k", "")
	_, other := sshKey(t, dir, "o", "")
	cases := []struct {
		name          string
		after, before uint64
		reason        string // "" = usable
	}{
		{"valid now", unix(-100), unix(100), ""},
		{"no end date", 0, forever, ""},
		{"starts this second", unix(0), unix(100), ""},
		{"ends next second", unix(-100), unix(1), ""},
		{"ends this second", unix(-100), unix(0), "it expired on " + certDate(unix(0))},
		{"expired", unix(-1000), unix(-1), "it expired on " + certDate(unix(-1))},
		{"long expired", 0, 1000, "it expired on " + certDate(1000)},
		{"not valid yet", unix(1), unix(1000), "it is not valid until " + certDate(unix(1))},
		{"far ahead", unix(86400), forever, "it is not valid until " + certDate(unix(86400))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := sshCertAt(t, dir, "cert.pub", signer.PublicKey(), pkgman.SSH_UserCert, c.after, c.before)
			err := checkCert(path, signer, testNow)
			if c.reason == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e := asAppError(t, err)
			if e.ID != "userman.cert_bad" || e.Args["reason"] != c.reason || e.Args["path"] != path {
				t.Fatalf("got %s %v", e.ID, e.Args)
			}
			if text := errman.Text(e); !pkgman.Strings_Contains(text, path) || !pkgman.Strings_Contains(text, c.reason) {
				t.Errorf("message %q", text)
			}
		})
	}
	// The older checks come first and keep their reasons.
	host := sshCertAt(t, dir, "host.pub", signer.PublicKey(), pkgman.SSH_HostCert, 0, unix(-1))
	if e := asAppError(t, checkCert(host, signer, testNow)); e.Args["reason"] != "it is a host certificate, not a user certificate" {
		t.Errorf("host: %v", e.Args)
	}
	wrong := sshCertAt(t, dir, "wrong.pub", other.PublicKey(), pkgman.SSH_UserCert, unix(1), forever)
	if e := asAppError(t, checkCert(wrong, signer, testNow)); e.Args["reason"] != "it was made for a different key" {
		t.Errorf("other key: %v", e.Args)
	}
}
