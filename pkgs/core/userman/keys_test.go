package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// canChmodDeny reports whether a folder without write permission stops this
// user, which is not so for root.
func canChmodDeny(t *testing.T, dir string) bool {
	t.Helper()
	pkgman.OS_Chmod(dir, 0o500)
	defer pkgman.OS_Chmod(dir, 0o700)
	probe := pkgman.Path_filepath_Join(dir, "probe")
	if pkgman.OS_WriteFile(probe, nil, 0o600) == nil {
		pkgman.OS_Remove(probe)
		return false
	}
	return true
}

func TestNewKey(t *testing.T) {
	st := newStore(t)
	a, err := GenerateKey()
	b, _ := GenerateKey()
	if err != nil || len(a.Bytes()) != keyLen || string(a.Bytes()) == string(b.Bytes()) {
		t.Fatalf("GenerateKey: %v", err)
	}
	key, err := st.NewKey("alice")
	if err != nil {
		t.Fatal(err)
	}
	if p := perm(t, st.KeysDir); p != 0o700 {
		t.Errorf("keys folder mode %o", p)
	}
	if p := perm(t, st.keyPath("alice")); p != st.KeyMode {
		t.Errorf("key mode %o, want %o", p, st.KeyMode)
	}
	got, err := st.LoadKey("alice")
	if err != nil || string(got.Bytes()) != string(key.Bytes()) {
		t.Fatalf("LoadKey: %v", err)
	}
	// NewKey never replaces a key.
	_, err = st.NewKey("alice")
	wantID(t, err, "userman.key_exists")
	if got, _ := st.LoadKey("alice"); string(got.Bytes()) != string(key.Bytes()) {
		t.Error("the key changed")
	}
	_, err = st.NewKey("../x")
	wantID(t, err, "userman.account_name_bad")
}

func TestSaveKey(t *testing.T) {
	st := newStore(t)
	old, _ := GenerateKey()
	next, _ := GenerateKey()
	if err := st.SaveKey("alice", old, false); err != nil {
		t.Fatal(err)
	}
	wantID(t, st.SaveKey("alice", next, false), "userman.key_exists")
	wantID(t, st.SaveKey("alice", secret("short"), true), "errman.internal")
	wantID(t, st.SaveKey("a b", next, true), "userman.account_name_bad")

	// The replace is written beside the old key and renamed over it, so the
	// old key stays until the new one is complete.
	if err := st.SaveKey("alice", next, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.LoadKey("alice"); string(got.Bytes()) != string(next.Bytes()) {
		t.Error("replace did not take")
	}
	if left, _ := pkgman.OS_ReadDir(st.KeysDir); len(left) != 1 {
		t.Errorf("keys folder holds %d files", len(left))
	}
}

func TestLoadKeyRefused(t *testing.T) {
	st := newStore(t)
	key, _ := st.NewKey("alice")
	path := st.keyPath("alice")

	_, err := st.LoadKey("bob")
	wantID(t, err, "userman.key_missing")

	pkgman.OS_Chmod(path, 0o440)
	_, err = st.LoadKey("alice")
	e := asAppError(t, err)
	if e.ID != "userman.key_open" || e.Args["mode"] != "0440" || e.Args["account"] != "alice" {
		t.Errorf("open mode: %s %v", e.ID, e.Args)
	}
	pkgman.OS_Chmod(path, 0o404)
	_, err = st.LoadKey("alice")
	wantID(t, err, "userman.key_open")
	pkgman.OS_Chmod(path, 0o600) // owner may write: still fine
	if _, err := st.LoadKey("alice"); err != nil {
		t.Errorf("mode 0600: %v", err)
	}

	writeFile(t, path, string(key.Bytes())+"x", 0o400)
	_, err = st.LoadKey("alice")
	wantID(t, err, "userman.key_damaged")
	writeFile(t, path, "", 0o400)
	_, err = st.LoadKey("alice")
	wantID(t, err, "userman.key_damaged")

	// A link is not used, even to a good key.
	pkgman.OS_Remove(path)
	real := pkgman.Path_filepath_Join(t.TempDir(), "real.key")
	writeFile(t, real, string(key.Bytes()), 0o400)
	pkgman.OS_Symlink(real, path)
	_, err = st.LoadKey("alice")
	wantID(t, err, "userman.key_damaged")
	pkgman.OS_Remove(path)

	// A folder in its place.
	pkgman.OS_MkdirAll(path, 0o700)
	_, err = st.LoadKey("alice")
	wantID(t, err, "userman.key_damaged")
	_, err = st.LoadKey("")
	wantID(t, err, "userman.account_name_bad")
}

func TestKeyFileSafe(t *testing.T) {
	path := pkgman.Path_filepath_Join(t.TempDir(), "k")
	for mode, ok := range map[pkgman.IO_fs_FileMode]bool{0o400: true, 0o600: true, 0o700: true, 0o440: false, 0o410: false, 0o401: false, 0o666: false} {
		writeFile(t, path, "x", mode)
		info, _ := pkgman.OS_Lstat(path)
		err := keyFileSafe("alice", path, info)
		if (err == nil) != ok {
			t.Errorf("mode %o: %v", mode, err)
		}
	}
}

func TestRemoveKey(t *testing.T) {
	st := newStore(t)
	st.NewKey("alice")
	path := st.keyPath("alice")

	// A second name for the same file shows what was left in it.
	seen := pkgman.Path_filepath_Join(pkgman.Path_filepath_Dir(st.KeysDir), "seen")
	if err := pkgman.OS_Link(path, seen); err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveKey("alice"); err != nil {
		t.Fatal(err)
	}
	if exists(path) {
		t.Error("key file still there")
	}
	data, _ := pkgman.OS_ReadFile(seen)
	if len(data) != keyLen || string(data) != string(make([]byte, keyLen)) {
		t.Error("the key was not overwritten with zeros")
	}

	if err := st.RemoveKey("alice"); err != nil {
		t.Errorf("missing key: %v", err)
	}
	wantID(t, st.RemoveKey("-x"), "userman.account_name_bad")

	// A link is removed; what it points at is not touched.
	target := pkgman.Path_filepath_Join(t.TempDir(), "other")
	writeFile(t, target, "keep me", 0o600)
	pkgman.OS_Symlink(target, path)
	if err := st.RemoveKey("alice"); err != nil || exists(path) {
		t.Errorf("link: %v", err)
	}
	if data, _ := pkgman.OS_ReadFile(target); string(data) != "keep me" {
		t.Error("the link's target changed")
	}

	// A failed removal names the account.
	st.NewKey("bob")
	if canChmodDeny(t, st.KeysDir) {
		pkgman.OS_Chmod(st.KeysDir, 0o500)
		err := st.RemoveKey("bob")
		pkgman.OS_Chmod(st.KeysDir, 0o700)
		e := asAppError(t, err)
		if e.ID != "userman.key_remove" || e.Args["account"] != "bob" {
			t.Errorf("got %s %v", e.ID, e.Args)
		}
	}
}

func TestPendingKey(t *testing.T) {
	st := newStore(t)
	old, _ := st.NewKey("alice")
	next, _ := GenerateKey()
	if err := st.savePending("alice", next); err != nil {
		t.Fatal(err)
	}
	if p := perm(t, st.pendingPath("alice")); p != st.KeyMode {
		t.Errorf("pending mode %o", p)
	}
	if got, err := st.loadPending("alice"); err != nil || string(got.Bytes()) != string(next.Bytes()) {
		t.Fatalf("loadPending: %v", err)
	}
	// Until promoted, the old key is the account's key.
	if got, _ := st.LoadKey("alice"); string(got.Bytes()) != string(old.Bytes()) {
		t.Error("the old key changed early")
	}
	if err := st.promotePending("alice"); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.LoadKey("alice"); string(got.Bytes()) != string(next.Bytes()) || exists(st.pendingPath("alice")) {
		t.Error("promote")
	}

	st.savePending("alice", old)
	st.removePending("alice")
	if exists(st.pendingPath("alice")) {
		t.Error("removePending left the file")
	}
	st.removePending("alice") // nothing there

	_, err := st.loadPending("alice")
	wantID(t, err, "userman.key_damaged")
	writeFile(t, st.pendingPath("alice"), "short", 0o400)
	_, err = st.loadPending("alice")
	wantID(t, err, "userman.key_damaged")
	writeFile(t, st.pendingPath("alice"), string(old.Bytes()), 0o644)
	_, err = st.loadPending("alice")
	wantID(t, err, "userman.key_open")
}

// keyFor after a reset that was stopped at each point.
func TestKeyFor(t *testing.T) {
	seal := func(key models.Secret) Account {
		blob, _ := Seal(key, "alice", FieldPassword, secret(alicePass))
		return Account{Secrets: map[string]string{FieldPassword: blob}}
	}
	setup := func(t *testing.T) (Store, models.Secret, models.Secret) {
		st := newStore(t)
		old, _ := st.NewKey("alice")
		next, _ := GenerateKey()
		st.savePending("alice", next)
		return st, old, next
	}

	t.Run("no pending key", func(t *testing.T) {
		st := newStore(t)
		old, _ := st.NewKey("alice")
		if k, err := st.keyFor("alice", seal(old)); err != nil || string(k.Bytes()) != string(old.Bytes()) {
			t.Errorf("%v", err)
		}
		_, err := st.keyFor("bob", Account{})
		wantID(t, err, "userman.key_missing")
	})
	t.Run("stopped before the save: old key opens", func(t *testing.T) {
		st, old, _ := setup(t)
		k, err := st.keyFor("alice", seal(old))
		if err != nil || string(k.Bytes()) != string(old.Bytes()) || exists(st.pendingPath("alice")) {
			t.Errorf("%v, pending left: %v", err, exists(st.pendingPath("alice")))
		}
	})
	t.Run("no secrets: old key kept", func(t *testing.T) {
		st, old, _ := setup(t)
		k, err := st.keyFor("alice", Account{})
		if err != nil || string(k.Bytes()) != string(old.Bytes()) || exists(st.pendingPath("alice")) {
			t.Errorf("%v", err)
		}
	})
	t.Run("stopped after the save: new key moved in", func(t *testing.T) {
		st, _, next := setup(t)
		k, err := st.keyFor("alice", seal(next))
		if err != nil || string(k.Bytes()) != string(next.Bytes()) || exists(st.pendingPath("alice")) {
			t.Fatalf("%v", err)
		}
		if got, _ := st.LoadKey("alice"); string(got.Bytes()) != string(next.Bytes()) {
			t.Error("the new key is not in place")
		}
	})
	t.Run("old key gone, new key opens", func(t *testing.T) {
		st, _, next := setup(t)
		pkgman.OS_Remove(st.keyPath("alice"))
		if k, err := st.keyFor("alice", seal(next)); err != nil || string(k.Bytes()) != string(next.Bytes()) {
			t.Errorf("%v", err)
		}
	})
	t.Run("neither key opens", func(t *testing.T) {
		st, _, _ := setup(t)
		stranger, _ := GenerateKey()
		_, err := st.keyFor("alice", seal(stranger))
		wantID(t, err, "userman.secret_undecryptable")
		if !exists(st.pendingPath("alice")) {
			t.Error("the pending key was removed though it may be needed")
		}
	})
	t.Run("old key gone, new key does not open", func(t *testing.T) {
		st, _, _ := setup(t)
		pkgman.OS_Remove(st.keyPath("alice"))
		stranger, _ := GenerateKey()
		_, err := st.keyFor("alice", seal(stranger))
		wantID(t, err, "userman.key_missing")
	})
}

func TestAnySecret(t *testing.T) {
	if f, b := anySecret(Account{}); f != "" || b != "" {
		t.Error("empty account")
	}
	both := Account{Secrets: map[string]string{FieldPassword: "p", FieldKeyPassphrase: "k"}}
	if f, b := anySecret(both); f != FieldPassword || b != "p" {
		t.Errorf("got %s", f)
	}
	only := Account{Secrets: map[string]string{FieldKeyPassphrase: "k", "other": "o"}}
	if f, _ := anySecret(only); f != FieldKeyPassphrase {
		t.Errorf("got %s", f)
	}
	key, _ := GenerateKey()
	blob, _ := Seal(key, "alice", FieldPassword, secret(alicePass))
	if !opens(key, "alice", FieldPassword, blob) || opens(key, "bob", FieldPassword, blob) {
		t.Error("opens")
	}
}

// A file where the keys folder should be makes every key action fail
// cleanly.
func TestKeysFolderBroken(t *testing.T) {
	st := newStore(t)
	writeFile(t, st.KeysDir, "not a folder", 0o600)
	key, _ := GenerateKey()
	_, err := st.NewKey("alice")
	wantID(t, err, "tools.folder_bad")
	wantID(t, st.SaveKey("alice", key, true), "tools.folder_bad")
	wantID(t, st.savePending("alice", key), "tools.folder_bad")
	_, err = st.LoadKey("alice")
	wantID(t, err, "tools.file_read")
	e := asAppError(t, st.RemoveKey("alice"))
	if e.ID != "userman.key_remove" || e.Args["account"] != "alice" {
		t.Errorf("got %s %v", e.ID, e.Args)
	}
	st.removePending("alice") // nothing to do, no error
}

func TestPromoteWithoutPending(t *testing.T) {
	st := newStore(t)
	st.NewKey("alice")
	e := asAppError(t, st.promotePending("alice"))
	if e.ID != "userman.key_remove" || e.Args["account"] != "alice" {
		t.Errorf("got %s %v", e.ID, e.Args)
	}
}

func TestZeroFile(t *testing.T) {
	dir := t.TempDir()
	if zeroFile(pkgman.Path_filepath_Join(dir, "missing"), 4, 0o600) == nil {
		t.Error("missing file")
	}
	if zeroFile(dir, 4, 0o700) == nil {
		t.Error("a folder")
	}
	f := pkgman.Path_filepath_Join(dir, "f")
	writeFile(t, f, "abcd", 0o400)
	if err := zeroFile(f, 4, 0o600); err != nil || readText(t, f) != "\x00\x00\x00\x00" {
		t.Errorf("%v", err)
	}
}
