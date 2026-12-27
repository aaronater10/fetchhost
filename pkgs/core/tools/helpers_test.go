package tools_test

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// newKey makes a throwaway ed25519 key pair and returns the public key as
// base64, the way the key lists hold it.
func newKey(t *testing.T) (string, pkgman.Crypto_ed25519_PrivateKey) {
	t.Helper()
	pub, priv, err := pkgman.Crypto_ed25519_GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return pkgman.Encoding_base64_StdEncoding.EncodeToString(pub), priv
}

// sign returns a base64 detached signature over data.
func sign(priv pkgman.Crypto_ed25519_PrivateKey, data []byte) []byte {
	return []byte(pkgman.Encoding_base64_StdEncoding.EncodeToString(pkgman.Crypto_ed25519_Sign(priv, data)))
}

// wantID fails unless err is an AppError with the given id.
func wantID(t *testing.T, err error, id string) *models.AppError {
	t.Helper()
	var e *models.AppError
	if err == nil || !pkgman.Errors_As(err, &e) || e == nil {
		t.Fatalf("want error %s, got %v", id, err)
	}
	if e.ID != id {
		t.Fatalf("want error %s, got %s (%v)", id, e.ID, e.Args)
	}
	return e
}

// perm returns the permission bits of path, not following a link.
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
	if err := pkgman.OS_WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
	if err := pkgman.OS_Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := pkgman.OS_ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
