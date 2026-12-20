package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// keyLen is the size of an account key: 32 bytes for AES-256.
const keyLen = 32

func (st Store) keyPath(account string) string {
	return pkgman.Path_filepath_Join(st.KeysDir, account+".key")
}

// GenerateKey makes a new random account key.
func GenerateKey() (models.Secret, error) {
	b := make([]byte, keyLen)
	if _, err := pkgman.Crypto_rand_Read(b); err != nil {
		return models.Secret{}, models.NewAppError("errman.internal", err)
	}
	return models.NewSecret(b), nil
}

// NewKey makes a key for account and saves it. It never replaces a key that
// is already there.
func (st Store) NewKey(account string) (models.Secret, error) {
	key, err := GenerateKey()
	if err != nil {
		return key, err
	}
	if err := st.SaveKey(account, key, false); err != nil {
		key.Wipe()
		return models.Secret{}, err
	}
	return key, nil
}

// SaveKey writes key as account's key file: raw bytes, the key mode, in a
// folder with the dir mode. An existing key is replaced only when replace is
// true, as when the account is reset.
func (st Store) SaveKey(account string, key models.Secret, replace bool) error {
	if err := checkName(account); err != nil {
		return err
	}
	if len(key.Bytes()) != keyLen {
		return models.NewAppError("errman.internal", pkgman.Errors_New("account key has the wrong size"))
	}
	if err := tools.EnsureDir(st.KeysDir, st.DirMode); err != nil {
		return err
	}
	path := st.keyPath(account)
	if !replace {
		if _, err := pkgman.OS_Lstat(path); err == nil {
			return models.NewAppError("userman.key_exists", nil).With("account", account)
		}
	}
	return tools.WriteFileAtomic(path, key.Bytes(), st.KeyMode)
}

// LoadKey reads account's key. A file that is not exactly the key size, or is
// not a plain file, is damaged.
func (st Store) LoadKey(account string) (models.Secret, error) {
	if err := checkName(account); err != nil {
		return models.Secret{}, err
	}
	path := st.keyPath(account)
	info, err := pkgman.OS_Lstat(path)
	if pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		return models.Secret{}, models.NewAppError("userman.key_missing", nil).With("account", account)
	}
	if err != nil {
		return models.Secret{}, models.NewAppError("tools.file_read", err).With("path", path)
	}
	if !info.Mode().IsRegular() || info.Size() != keyLen {
		return models.Secret{}, models.NewAppError("userman.key_damaged", nil).With("account", account)
	}
	b, err := pkgman.OS_ReadFile(path)
	if err != nil {
		return models.Secret{}, models.NewAppError("tools.file_read", err).With("path", path)
	}
	if len(b) != keyLen {
		key := models.NewSecret(b)
		key.Wipe()
		return models.Secret{}, models.NewAppError("userman.key_damaged", nil).With("account", account)
	}
	return models.NewSecret(b), nil
}

// RemoveKey overwrites account's key file with zeros and deletes it. A
// missing file is not an error. A link is removed without touching what it
// points at.
func (st Store) RemoveKey(account string) error {
	if err := checkName(account); err != nil {
		return err
	}
	path := st.keyPath(account)
	info, err := pkgman.OS_Lstat(path)
	if pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		return nil
	}
	if err != nil {
		return removeError(account, err)
	}
	if info.Mode().IsRegular() {
		if err := zeroFile(path, info.Size(), st.FileMode); err != nil {
			return removeError(account, err)
		}
	}
	if err := pkgman.OS_Remove(path); err != nil {
		return removeError(account, err)
	}
	return nil
}

// zeroFile writes zeros over a file's contents. The key file is read-only, so
// it is made writable first.
func zeroFile(path string, size int64, mode pkgman.IO_fs_FileMode) error {
	if err := pkgman.OS_Chmod(path, mode); err != nil {
		return err
	}
	f, err := pkgman.OS_OpenFile(path, pkgman.OS_O_WRONLY, 0)
	if err != nil {
		return err
	}
	if _, err := f.Write(make([]byte, size)); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func removeError(account string, cause error) error {
	return models.NewAppError("userman.key_remove", cause).With("account", account)
}
