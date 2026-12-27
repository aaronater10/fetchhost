package tools_test

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

var managed = []string{"commands.fhdb", "os_linux.fhdb"}

// signedDB writes the managed files into a new DB folder and returns it with
// a manifest listing their hashes, signed with priv.
func signedDB(t *testing.T, priv pkgman.Crypto_ed25519_PrivateKey) (dbDir string, manifest, sig []byte) {
	t.Helper()
	dbDir = t.TempDir()
	files := map[string]string{}
	for _, name := range managed {
		data := "contents of " + name + "\n"
		writeFile(t, pkgman.Path_filepath_Join(dbDir, name), data, 0o644)
		files[name] = tools.SHA256Hex([]byte(data))
	}
	manifest, err := pkgman.JSON_Marshal(models.DBManifest{ManifestVersion: 1, DBVersion: "0.1.0", Files: files})
	if err != nil {
		t.Fatal(err)
	}
	return dbDir, manifest, sign(priv, manifest)
}

func TestDBRecordWriteRead(t *testing.T) {
	dir := pkgman.Path_filepath_Join(t.TempDir(), "state")
	if err := tools.WriteDBRecord(dir, []byte("manifest"), []byte("sig"), 0o700, 0o400); err != nil {
		t.Fatal(err)
	}
	m, s, err := tools.ReadDBRecord(dir)
	if err != nil || string(m) != "manifest" || string(s) != "sig" {
		t.Fatalf("read %q %q %v", m, s, err)
	}
	if got := perm(t, dir); got != 0o700 {
		t.Errorf("folder mode %o, want 700", got)
	}
	for _, name := range []string{models.DBManifestFile, models.DBManifestSigFile} {
		if got := perm(t, pkgman.Path_filepath_Join(dir, name)); got != 0o400 {
			t.Errorf("%s mode %o, want 400", name, got)
		}
	}

	// A second write replaces read-only files.
	if err := tools.WriteDBRecord(dir, []byte("manifest 2"), []byte("sig 2"), 0o700, 0o400); err != nil {
		t.Fatal(err)
	}
	if m, s, _ := tools.ReadDBRecord(dir); string(m) != "manifest 2" || string(s) != "sig 2" {
		t.Errorf("after replace: %q %q", m, s)
	}
}

func TestDBRecordReadMissing(t *testing.T) {
	_, _, err := tools.ReadDBRecord(t.TempDir())
	if !pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		t.Fatalf("want a not-exist error, got %v", err)
	}
}

func TestDBRecordBackupRestore(t *testing.T) {
	dir := t.TempDir()
	if err := tools.WriteDBRecord(dir, []byte("old manifest"), []byte("old sig"), 0o700, 0o400); err != nil {
		t.Fatal(err)
	}
	backup := tools.BackupDBRecord(dir)
	if err := tools.WriteDBRecord(dir, []byte("new manifest"), []byte("new sig"), 0o700, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := tools.RestoreDBRecord(dir, backup, 0o400); err != nil {
		t.Fatal(err)
	}
	m, s, err := tools.ReadDBRecord(dir)
	if err != nil || string(m) != "old manifest" || string(s) != "old sig" {
		t.Fatalf("restored %q %q %v", m, s, err)
	}

	// A backup of no record restores to no record.
	empty := t.TempDir()
	none := tools.BackupDBRecord(empty)
	if err := tools.WriteDBRecord(empty, []byte("m"), []byte("s"), 0o700, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := tools.RestoreDBRecord(empty, none, 0o400); err != nil {
		t.Fatal(err)
	}
	if _, _, err := tools.ReadDBRecord(empty); !pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		t.Fatalf("want no record, got %v", err)
	}
	if entries, _ := pkgman.OS_ReadDir(empty); len(entries) != 0 {
		t.Errorf("want an empty folder, got %d entries", len(entries))
	}
}

func TestCheckDBRecord(t *testing.T) {
	pub, priv := newKey(t)
	other, otherPriv := newKey(t)

	t.Run("matching record", func(t *testing.T) {
		dbDir, manifest, sig := signedDB(t, priv)
		state := t.TempDir()
		tools.WriteDBRecord(state, manifest, sig, 0o700, 0o400)
		if err := tools.CheckDBRecord(state, dbDir, managed, []string{pub}); err != nil {
			t.Fatalf("want ok, got %v", err)
		}
	})
	t.Run("changed managed file", func(t *testing.T) {
		dbDir, manifest, sig := signedDB(t, priv)
		state := t.TempDir()
		tools.WriteDBRecord(state, manifest, sig, 0o700, 0o400)
		writeFile(t, pkgman.Path_filepath_Join(dbDir, managed[1]), "edited\n", 0o644)
		e := wantID(t, tools.CheckDBRecord(state, dbDir, managed, []string{pub}), "dbman.integrity_failed")
		if e.Args["file"] != managed[1] {
			t.Errorf("names %q, want %q", e.Args["file"], managed[1])
		}
	})
	t.Run("missing managed file", func(t *testing.T) {
		dbDir, manifest, sig := signedDB(t, priv)
		state := t.TempDir()
		tools.WriteDBRecord(state, manifest, sig, 0o700, 0o400)
		pkgman.OS_Remove(pkgman.Path_filepath_Join(dbDir, managed[0]))
		wantID(t, tools.CheckDBRecord(state, dbDir, managed, []string{pub}), "dbman.integrity_failed")
	})
	t.Run("bad signature", func(t *testing.T) {
		dbDir, manifest, _ := signedDB(t, priv)
		state := t.TempDir()
		tools.WriteDBRecord(state, manifest, []byte("not a signature"), 0o700, 0o400)
		wantID(t, tools.CheckDBRecord(state, dbDir, managed, []string{pub}), "dbman.integrity_record_bad")
	})
	t.Run("signed by a key not in the list", func(t *testing.T) {
		dbDir, manifest, _ := signedDB(t, priv)
		state := t.TempDir()
		tools.WriteDBRecord(state, manifest, sign(otherPriv, manifest), 0o700, 0o400)
		wantID(t, tools.CheckDBRecord(state, dbDir, managed, []string{pub}), "dbman.integrity_record_bad")
		// The same record passes once that key is listed.
		if err := tools.CheckDBRecord(state, dbDir, managed, []string{pub, other}); err != nil {
			t.Fatalf("want ok with both keys, got %v", err)
		}
	})
	t.Run("missing record", func(t *testing.T) {
		dbDir, _, _ := signedDB(t, priv)
		wantID(t, tools.CheckDBRecord(t.TempDir(), dbDir, managed, []string{pub}), "dbman.integrity_record_missing")
	})
}
