package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// Made-up secrets. No test output may show them.
const (
	alicePass  = "alice-secret"
	bobPass    = "bob-secret-2"
	keyPass    = "key-phrase-1"
	newPass    = "alice-secret-new"
	otherPhase = "not-the-phrase"
)

var allSecrets = []string{alicePass, bobPass, keyPass, newPass, otherPhase}

// testConf holds the values the shipped app conf uses.
func testConf() models.Conf {
	var c models.Conf
	c.User = models.ConfUser{PasswordVerification: true, ConfirmSensitive: true, StoreKeyPassphrase: true, ConfirmUpdates: true, UpdateNotices: true}
	c.Argman = models.ConfArgman{MaxTargets: 10000, MaxTargetsLimit: 100000}
	c.Jobman = models.ConfJobman{MaxJobsAtTime: 10, MaxJobsLimit: 500}
	c.Conman = models.ConfConman{CommandTimeoutSec: 30, HostKeyPolicy: models.HostKeyAcceptNew,
		ExecShell: []string{"sh", "-c"}, MaxOutputMB: 1, MaxOutputLimitMB: 20, CommandTimeoutLimitSec: 3600}
	c.Security = models.ConfSecurity{PasswordVerifyHours: 24}
	return c
}

// newStore puts user.conf and the keys in a temp folder. HOME is moved
// there too, so nothing can reach the real one.
func newStore(t *testing.T) Store {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	return Store{
		ConfFile: pkgman.Path_filepath_Join(dir, ".fetchhost", "user.conf"),
		KeysDir:  pkgman.Path_filepath_Join(dir, ".fetchhost", "keys"),
		Conf:     testConf(),
		DirMode:  0o700, FileMode: 0o600, KeyMode: 0o400,
	}
}

// fakeAsk answers from a script, in order, and records every question.
// "!stop" or the end of the script fails the question, as Ctrl-C would.
type fakeAsk struct {
	script []string
	asked  []string
}

var errStopped = pkgman.Errors_New("stopped")

func (f *fakeAsk) next(kind, prompt string) (string, error) {
	f.asked = append(f.asked, kind+": "+prompt)
	if len(f.script) == 0 {
		return "", errStopped
	}
	a := f.script[0]
	f.script = f.script[1:]
	if a == "!stop" {
		return "", errStopped
	}
	return a, nil
}

func (f *fakeAsk) AskLine(_ pkgman.Context_Context, p string) (string, error) {
	return f.next("line", p)
}

func (f *fakeAsk) AskYesNo(_ pkgman.Context_Context, p string) (bool, error) {
	a, err := f.next("yesno", p)
	return a == "y", err
}

func (f *fakeAsk) AskSecret(_ pkgman.Context_Context, p string) (models.Secret, error) {
	a, err := f.next("secret", p)
	return models.NewSecret([]byte(a)), err
}

// testManager is a Manager on a temp store, with its screen kept.
type testManager struct {
	*Manager
	ask *fakeAsk
	out *pkgman.Bytes_Buffer
}

func newManager(t *testing.T, script ...string) *testManager {
	t.Helper()
	st := newStore(t)
	ask := &fakeAsk{script: script}
	out := &pkgman.Bytes_Buffer{}
	m := &Manager{Store: st, StateDir: pkgman.Path_filepath_Join(pkgman.Path_filepath_Dir(st.ConfFile), "state"),
		Ask: ask, Out: out, AppVersion: "0.1.0"}
	return &testManager{m, ask, out}
}

// answer replaces the rest of the script.
func (m *testManager) answer(script ...string) {
	m.ask.script, m.ask.asked = script, nil
}

func ctx() pkgman.Context_Context { return pkgman.Context_Background() }

func wantID(t *testing.T, err error, id string) {
	t.Helper()
	var e *models.AppError
	if !pkgman.Errors_As(err, &e) || e.ID != id {
		t.Fatalf("want error %s, got %v", id, err)
	}
}

func asAppError(t *testing.T, err error) *models.AppError {
	t.Helper()
	var e *models.AppError
	if !pkgman.Errors_As(err, &e) {
		t.Fatalf("want an app error, got %v", err)
	}
	return e
}

// noSecrets fails if any test secret shows up in the text.
func noSecrets(t *testing.T, what, text string) {
	t.Helper()
	for _, s := range allSecrets {
		if pkgman.Strings_Contains(text, s) {
			t.Errorf("%s shows a secret", what)
		}
	}
}

func secret(s string) models.Secret { return models.NewSecret([]byte(s)) }

func perm(t *testing.T, path string) pkgman.IO_fs_FileMode {
	t.Helper()
	info, err := pkgman.OS_Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func writeFile(t *testing.T, path, data string, mode pkgman.IO_fs_FileMode) {
	t.Helper()
	if err := pkgman.OS_MkdirAll(pkgman.Path_filepath_Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	pkgman.OS_Remove(path)
	if err := pkgman.OS_WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
	pkgman.OS_Chmod(path, mode)
}

func exists(path string) bool {
	_, err := pkgman.OS_Lstat(path)
	return err == nil
}

// sshKey writes a throwaway ed25519 private key, locked when pass is set.
func sshKey(t *testing.T, dir, name, pass string) (string, pkgman.SSH_Signer) {
	t.Helper()
	_, priv, err := pkgman.Crypto_ed25519_GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	var block *pkgman.Encoding_pem_Block
	if pass == "" {
		block, err = pkgman.SSH_MarshalPrivateKey(priv, "")
	} else {
		block, err = pkgman.SSH_MarshalPrivateKeyWithPassphrase(priv, "", []byte(pass))
	}
	if err != nil {
		t.Fatal(err)
	}
	path := pkgman.Path_filepath_Join(dir, name)
	writeFile(t, path, string(pkgman.Encoding_pem_EncodeToMemory(block)), 0o600)
	signer, err := pkgman.SSH_NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return path, signer
}

// sshCert writes a certificate for key, signed by a throwaway authority.
func sshCert(t *testing.T, dir, name string, key pkgman.SSH_PublicKey, certType uint32, validBefore uint64) string {
	t.Helper()
	return sshCertAt(t, dir, name, key, certType, 0, validBefore)
}

// sshCertAt is sshCert with a start date too.
func sshCertAt(t *testing.T, dir, name string, key pkgman.SSH_PublicKey, certType uint32, validAfter, validBefore uint64) string {
	t.Helper()
	_, caKey, err := pkgman.Crypto_ed25519_GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := pkgman.SSH_NewSignerFromKey(caKey)
	if err != nil {
		t.Fatal(err)
	}
	cert := &pkgman.SSH_Certificate{Key: key, CertType: certType, KeyId: "alice",
		ValidPrincipals: []string{"alice"}, ValidAfter: validAfter, ValidBefore: validBefore}
	if err := cert.SignCert(pkgman.Crypto_rand_Reader, ca); err != nil {
		t.Fatal(err)
	}
	path := pkgman.Path_filepath_Join(dir, name)
	writeFile(t, path, string(pkgman.SSH_MarshalAuthorizedKey(cert)), 0o644)
	return path
}

// addAccount saves an account with a new key and the given secrets sealed.
func (m *testManager) addAccount(t *testing.T, uc *UserConf, name string, a Account, secrets map[string]string) {
	t.Helper()
	key, err := m.Store.NewKey(name)
	if err != nil {
		t.Fatal(err)
	}
	if a.Secrets == nil {
		a.Secrets = map[string]string{}
	}
	for f, s := range secrets {
		if a.Secrets[f], err = Seal(key, name, f, secret(s)); err != nil {
			t.Fatal(err)
		}
	}
	a.Created, a.KeyCreated = stamp(), stamp()
	uc.Accounts[name] = a
	if err := m.Store.Save(uc); err != nil {
		t.Fatal(err)
	}
}

func (m *testManager) load(t *testing.T) *UserConf {
	t.Helper()
	uc, err := m.Store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return uc
}

// forever is a certificate that never runs out.
const forever = ^uint64(0)

// fixedClock is a clock that stays at one time.
type fixedClock struct{ t pkgman.Time_Time }

func (c fixedClock) Now() pkgman.Time_Time { return c.t }

// testNow is the time the certificate tests run at.
var testNow = pkgman.Time_Unix(1780315200, 0) // 2026-06-01 12:00:00 UTC

// unix is testNow moved by some seconds, as a certificate date.
func unix(offset int64) uint64 { return uint64(testNow.Unix() + offset) }

// certDate is how a certificate date is shown in messages.
func certDate(v uint64) string {
	return pkgman.Time_Unix(int64(v), 0).Format("2006-01-02 15:04:05")
}
