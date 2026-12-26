package tools

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// VerifyDetached checks an ed25519 signature over data. publicKeys and sig are
// base64 text; whitespace around sig is ignored. It returns nil only when one
// of the keys verifies the signature.
func VerifyDetached(publicKeys []string, data, sig []byte) *models.AppError {
	raw, err := pkgman.Encoding_base64_StdEncoding.DecodeString(pkgman.Strings_TrimSpace(string(sig)))
	if err != nil || len(raw) != pkgman.Crypto_ed25519_SignatureSize {
		return models.NewAppError("tools.signature_bad", nil)
	}
	for _, k := range publicKeys {
		pub, err := pkgman.Encoding_base64_StdEncoding.DecodeString(k)
		if err != nil || len(pub) != pkgman.Crypto_ed25519_PublicKeySize {
			continue
		}
		if pkgman.Crypto_ed25519_Verify(pkgman.Crypto_ed25519_PublicKey(pub), data, raw) {
			return nil
		}
	}
	return models.NewAppError("tools.signature_bad", nil)
}

// SHA256Hex returns the SHA-256 of data in lowercase hex.
func SHA256Hex(data []byte) string {
	sum := pkgman.Crypto_sha256_Sum256(data)
	return pkgman.Encoding_hex_EncodeToString(sum[:])
}
