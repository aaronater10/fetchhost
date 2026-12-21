package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
)

// keyNeedsPassphrase reads an SSH private key file and says whether it is
// locked with a passphrase. A file that is not a key is an error.
func keyNeedsPassphrase(path string) (bool, error) {
	pem, err := pkgman.OS_ReadFile(path)
	if err != nil {
		return false, models.NewAppError("userman.key_file_missing", nil).With("path", path)
	}
	defer clear(pem)
	_, err = pkgman.SSH_ParsePrivateKey(pem)
	var missing *pkgman.SSH_PassphraseMissingError
	switch {
	case err == nil:
		return false, nil
	case pkgman.Errors_As(err, &missing):
		return true, nil
	}
	return false, models.NewAppError("userman.key_file_bad", nil).With("path", path)
}

// loadSigner parses the key, with the passphrase when it has one.
func loadSigner(path string, passphrase models.Secret) (pkgman.SSH_Signer, error) {
	pem, err := pkgman.OS_ReadFile(path)
	if err != nil {
		return nil, models.NewAppError("userman.key_file_missing", nil).With("path", path)
	}
	defer clear(pem)
	var signer pkgman.SSH_Signer
	if passphrase.Empty() {
		signer, err = pkgman.SSH_ParsePrivateKey(pem)
	} else {
		signer, err = pkgman.SSH_ParsePrivateKeyWithPassphrase(pem, passphrase.Bytes())
	}
	if err != nil {
		return nil, models.NewAppError("userman.passphrase_wrong", nil).With("path", path)
	}
	return signer, nil
}

// checkCert makes sure path is an OpenSSH user certificate for signer's key.
func checkCert(path string, signer pkgman.SSH_Signer) error {
	line, err := pkgman.OS_ReadFile(path)
	if err != nil {
		return models.NewAppError("userman.cert_bad", nil).With("path", path).With("reason", "it could not be read")
	}
	pub, _, _, _, err := pkgman.SSH_ParseAuthorizedKey(line)
	cert, ok := pub.(*pkgman.SSH_Certificate)
	if err != nil || !ok {
		return models.NewAppError("userman.cert_bad", nil).With("path", path).With("reason", "it is not an OpenSSH certificate")
	}
	if cert.CertType != pkgman.SSH_UserCert {
		return models.NewAppError("userman.cert_bad", nil).With("path", path).With("reason", "it is a host certificate, not a user certificate")
	}
	if string(cert.Key.Marshal()) != string(signer.PublicKey().Marshal()) {
		return models.NewAppError("userman.cert_bad", nil).With("path", path).With("reason", "it was made for a different key")
	}
	return nil
}

// keyAnswer is what the key questions gave.
type keyAnswer struct {
	File       string
	Cert       string
	Passphrase models.Secret // empty when the key has none, or it is not kept
	Locked     bool          // the key needs a passphrase
}

// askKeyFile asks for the private key file until one parses. current is kept
// on Enter when set. A locked key's passphrase is asked for and checked.
func (m *Manager) askKeyFile(ctx pkgman.Context_Context, current string) (string, bool, error) {
	prompt := "Private key file, for example ~/.ssh/id_ed25519:"
	if current != "" {
		prompt = "Private key file [Enter = keep " + current + "]:"
	}
	for i := 0; i < tries; i++ {
		answer, err := m.askLine(ctx, prompt)
		if err != nil {
			return "", false, err
		}
		if answer == "" && current != "" {
			answer = current
		}
		path := expandHome(answer)
		if !pkgman.Path_filepath_IsAbs(path) {
			m.say("Give the full path, starting with / or ~/.")
			continue
		}
		locked, err := keyNeedsPassphrase(path)
		if err != nil {
			m.say(sayError(err))
			continue
		}
		return pkgman.Path_filepath_Clean(path), locked, nil
	}
	return "", false, models.NewAppError("userman.too_many_tries", nil)
}

// askPassphrase asks for a locked key's passphrase until it opens the key.
func (m *Manager) askPassphrase(ctx pkgman.Context_Context, file string, allowBlank bool) (models.Secret, pkgman.SSH_Signer, error) {
	prompt := "Passphrase for the key:"
	if allowBlank {
		prompt = "Passphrase for the key (Enter = keep):"
	}
	for i := 0; i < tries; i++ {
		pass, err := m.askSecret(ctx, prompt, allowBlank)
		if err != nil || pass.Empty() {
			return pass, nil, err
		}
		signer, err := loadSigner(file, pass)
		if err == nil {
			return pass, signer, nil
		}
		pass.Wipe()
		m.say("That passphrase does not open the key.")
	}
	return models.Secret{}, nil, models.NewAppError("userman.too_many_tries", nil)
}

// askCert asks for an optional certificate and checks it matches the key.
func (m *Manager) askCert(ctx pkgman.Context_Context, current string, signer pkgman.SSH_Signer) (string, error) {
	prompt := "Certificate file, if the key has one (Enter = none):"
	if current != "" {
		prompt = "Certificate file [Enter = keep " + current + ", r = none]:"
	}
	for i := 0; i < tries; i++ {
		answer, err := m.askLine(ctx, prompt)
		if err != nil {
			return "", err
		}
		switch {
		case answer == "" && current == "":
			return "", nil
		case answer == "r" && current != "":
			return "", nil
		case answer == "":
			answer = current
		}
		path := expandHome(answer)
		if !pkgman.Path_filepath_IsAbs(path) {
			m.say("Give the full path, starting with / or ~/.")
			continue
		}
		if signer == nil {
			return pkgman.Path_filepath_Clean(path), nil // checked when the key can be opened
		}
		if err := checkCert(path, signer); err != nil {
			m.say(sayError(err))
			continue
		}
		return pkgman.Path_filepath_Clean(path), nil
	}
	return "", models.NewAppError("userman.too_many_tries", nil)
}

// sayError is the short text of an error, for a note while asking.
func sayError(err error) string {
	var e *models.AppError
	if pkgman.Errors_As(err, &e) {
		return errman.Text(e)
	}
	return err.Error()
}
