package dbman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// testKey is a throwaway key pair made for one test.
type testKey struct {
	pub  string
	priv pkgman.Crypto_ed25519_PrivateKey
}

func newKey(t *testing.T) testKey {
	t.Helper()
	pub, priv, err := pkgman.Crypto_ed25519_GenerateKey(pkgman.Crypto_rand_Reader)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{pkgman.Encoding_base64_StdEncoding.EncodeToString(pub), priv}
}

func (k testKey) sign(data []byte) []byte {
	return []byte(pkgman.Encoding_base64_StdEncoding.EncodeToString(pkgman.Crypto_ed25519_Sign(k.priv, data)))
}

// record writes a signed record of the set's managed files to a new state folder.
func record(t *testing.T, s *dbSet, k testKey) string {
	t.Helper()
	m := models.DBManifest{ManifestVersion: 1, DBVersion: "1.2.0", Files: map[string]string{}}
	for name, data := range managedMap(s) {
		m.Files[name] = tools.SHA256Hex(data)
	}
	manifest, err := pkgman.JSON_MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	if err := tools.WriteDBRecord(state, manifest, k.sign(manifest), 0o700, 0o600); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestIntegrity(t *testing.T) {
	k := newKey(t)
	s := newSet(t).withCustom(t)
	s.write(t)
	state := record(t, s, k)
	check := Integrity(state, testFiles, []string{k.pub})
	if err := check(s.dbDir); err != nil {
		t.Fatalf("good: %v %v", err, err.Cause)
	}
	o := s.options(true)
	o.Integrity = check
	if _, err := Load(o); err != nil {
		t.Fatalf("load: %v", err)
	}
	// Another trusted key in the list is fine.
	if err := Integrity(state, testFiles, []string{newKey(t).pub, k.pub})(s.dbDir); err != nil {
		t.Errorf("two keys: %v", err)
	}
	// Custom files are not part of the record.
	s.customCmds = append(s.customCmds, ' ')
	s.write(t)
	if err := check(s.dbDir); err != nil {
		t.Errorf("custom changed: %v", err)
	}

	// A changed or missing managed file names the file.
	for _, name := range ManagedNames(testFiles) {
		path := pkgman.Path_filepath_Join(s.dbDir, name)
		data, _ := pkgman.OS_ReadFile(path)
		pkgman.OS_WriteFile(path, append(data, '\n'), 0o644)
		err := check(s.dbDir)
		wantID(t, err, "dbman.integrity_failed")
		if err.Args["file"] != name {
			t.Errorf("changed %s: %v", name, err.Args)
		}
		o.Integrity = check
		if _, err := Load(o); err == nil || err.ID != "dbman.integrity_failed" {
			t.Errorf("load after change: %v", err)
		}
		pkgman.OS_Remove(path)
		if err := check(s.dbDir); err == nil || err.ID != "dbman.integrity_failed" || err.Args["file"] != name {
			t.Errorf("missing %s: %v", name, err)
		}
		pkgman.OS_WriteFile(path, data, 0o644)
	}
	if err := check(s.dbDir); err != nil {
		t.Fatalf("restored: %v", err)
	}

	// Another key, or no key.
	err := Integrity(state, testFiles, []string{newKey(t).pub})(s.dbDir)
	wantID(t, err, "dbman.integrity_record_bad")
	if err.Args["dir"] != state {
		t.Errorf("args %v", err.Args)
	}
	wantID(t, Integrity(state, testFiles, nil)(s.dbDir), "dbman.integrity_record_bad")

	// A bad signature.
	sigPath := ""
	entries, _ := pkgman.OS_ReadDir(state)
	for _, e := range entries {
		if e.Name() != models.DBManifestFile {
			sigPath = pkgman.Path_filepath_Join(state, e.Name())
		}
	}
	good, _ := pkgman.OS_ReadFile(sigPath)
	for _, sig := range [][]byte{k.sign([]byte("other")), []byte("not base64!"), []byte("")} {
		pkgman.OS_WriteFile(sigPath, sig, 0o600)
		wantID(t, check(s.dbDir), "dbman.integrity_record_bad")
	}
	pkgman.OS_WriteFile(sigPath, good, 0o600)

	// A signed record that leaves a managed file out.
	m := models.DBManifest{ManifestVersion: 1, DBVersion: "1.2.0", Files: map[string]string{testFiles.Commands: tools.SHA256Hex(s.commands)}}
	manifest, _ := pkgman.JSON_Marshal(m)
	part := t.TempDir()
	if err := tools.WriteDBRecord(part, manifest, k.sign(manifest), 0o700, 0o600); err != nil {
		t.Fatal(err)
	}
	wantID(t, Integrity(part, testFiles, []string{k.pub})(s.dbDir), "dbman.integrity_record_bad")

	// No record.
	none := t.TempDir()
	err = Integrity(none, testFiles, []string{k.pub})(s.dbDir)
	wantID(t, err, "dbman.integrity_record_missing")
	if err.Args["dir"] != none {
		t.Errorf("args %v", err.Args)
	}
	// With no check, Load does not look for a record.
	o.Integrity = nil
	if _, err := Load(o); err != nil {
		t.Errorf("nil check: %v", err)
	}
}
