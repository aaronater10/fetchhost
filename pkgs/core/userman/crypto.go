package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// Secret fields stored for an account.
const (
	FieldPassword      = "password"
	FieldKeyPassphrase = "key_passphrase"
)

// sealPrefix starts the associated data, so a blob is tied to this layout,
// its account and its field.
const sealPrefix = "fetchhost/1:"

func associated(account, field string) []byte {
	return []byte(sealPrefix + account + ":" + field)
}

// Seal encrypts plaintext with AES-256-GCM under account's key. The blob is
// a random 12-byte nonce, then the ciphertext, in base64. It cannot be
// opened under another account or field. The caller wipes plaintext.
func Seal(key models.Secret, account, field string, plaintext models.Secret) (string, error) {
	if err := checkName(account); err != nil {
		return "", err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	blob := gcm.Seal(nil, nil, plaintext.Bytes(), associated(account, field))
	return pkgman.Encoding_base64_StdEncoding.EncodeToString(blob), nil
}

// Open decrypts a blob made by Seal. A wrong key, account or field, or a
// changed blob, gives secret_undecryptable. The caller wipes the result.
func Open(key models.Secret, account, field, blob string) (models.Secret, error) {
	if err := checkName(account); err != nil {
		return models.Secret{}, err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return models.Secret{}, err
	}
	raw, err := pkgman.Encoding_base64_StdEncoding.DecodeString(blob)
	if err != nil {
		return models.Secret{}, undecryptable(account)
	}
	plain, err := gcm.Open(nil, nil, raw, associated(account, field))
	if err != nil {
		return models.Secret{}, undecryptable(account)
	}
	return models.NewSecret(plain), nil
}

func newGCM(key models.Secret) (pkgman.Crypto_cipher_AEAD, error) {
	if len(key.Bytes()) != keyLen {
		return nil, models.NewAppError("errman.internal", pkgman.Errors_New("account key has the wrong size"))
	}
	block, err := pkgman.Crypto_aes_NewCipher(key.Bytes())
	if err != nil {
		return nil, models.NewAppError("errman.internal", nil)
	}
	gcm, err := pkgman.Crypto_cipher_NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, models.NewAppError("errman.internal", nil)
	}
	return gcm, nil
}

func undecryptable(account string) error {
	return models.NewAppError("userman.secret_undecryptable", nil).With("account", account)
}
