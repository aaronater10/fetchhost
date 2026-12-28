// Package signkit holds what the release tools share: reading a signing key
// and signing with it. A key is never printed, not even in an error.
package signkit

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

const seedSize = 32

// Encode turns a public key into the text the app's key lists hold.
func Encode(pub pkgman.Crypto_ed25519_PublicKey) string {
	return pkgman.Encoding_base64_StdEncoding.EncodeToString(pub)
}

// EncodeSeed turns a private key into the text keygen saves.
func EncodeSeed(key pkgman.Crypto_ed25519_PrivateKey) string {
	return pkgman.Encoding_base64_StdEncoding.EncodeToString(key.Seed())
}

// ParseKey reads a private key: base64 of its 32-byte seed.
func ParseKey(text string) (pkgman.Crypto_ed25519_PrivateKey, error) {
	seed, err := pkgman.Encoding_base64_StdEncoding.DecodeString(pkgman.Strings_TrimSpace(text))
	if err != nil || len(seed) != seedSize {
		return nil, pkgman.Errors_New("the signing key is not base64 of a 32-byte ed25519 seed")
	}
	return pkgman.Crypto_ed25519_NewKeyFromSeed(seed), nil
}

// KeyFromEnv reads the private key from an environment variable.
func KeyFromEnv(name string) (pkgman.Crypto_ed25519_PrivateKey, error) {
	text := pkgman.OS_Getenv(name)
	if pkgman.Strings_TrimSpace(text) == "" {
		return nil, pkgman.Errors_New(name + " is not set, so there is no signing key")
	}
	return ParseKey(text)
}

// Sign returns the signature file for data. It fails when the app, which
// trusts only the keys in trusted, would not accept it.
func Sign(key pkgman.Crypto_ed25519_PrivateKey, data []byte, trusted []string) ([]byte, error) {
	sig := []byte(pkgman.Encoding_base64_StdEncoding.EncodeToString(pkgman.Crypto_ed25519_Sign(key, data)) + "\n")
	if err := tools.VerifyDetached(trusted, data, sig); err != nil {
		return nil, pkgman.Errors_New("the app does not trust this signing key: its public key is not in the app's key list")
	}
	return sig, nil
}

// testKeys are the public keys of the throwaway development keys. Nothing
// published may trust them.
var testKeys = map[string]bool{
	"z88msmtVzNWhOzPGSOFNyd1h57G4qeGeGeWbPwWwq0E=": true,
	"COF3g7LESmyokFPIqNxXC1vu+ScFRtucenjg4E5PUPs=": true,
}

// CheckKeys refuses a key list that is empty, holds something that is not a
// public key, or still holds a development test key.
func CheckKeys(name string, keys []string) error {
	if len(keys) == 0 {
		return pkgman.Errors_New(name + " has no public key")
	}
	for _, k := range keys {
		raw, err := pkgman.Encoding_base64_StdEncoding.DecodeString(k)
		if err != nil || len(raw) != pkgman.Crypto_ed25519_PublicKeySize {
			return pkgman.Errors_New(name + " holds something that is not a public key")
		}
		if testKeys[k] {
			return pkgman.Errors_New(name + " still holds a development test key; put the real public key there first")
		}
	}
	return nil
}

// Main runs a tool and returns its exit code. Errors go to stderr.
func Main(tool string, run func(args []string, out pkgman.IO_Writer) error) int {
	if err := run(pkgman.OS_Args[1:], pkgman.OS_Stdout); err != nil {
		pkgman.Fmt_Fprintln(pkgman.OS_Stderr, tool+": "+Text(err))
		return 1
	}
	return 0
}

// Text is an error as one message, with an app error's catalog text and cause.
func Text(err error) string {
	var e *models.AppError
	if !pkgman.Errors_As(err, &e) {
		return err.Error()
	}
	text := errman.Text(e)
	if e.Cause != nil {
		text += " (" + e.Cause.Error() + ")"
	}
	return text
}
