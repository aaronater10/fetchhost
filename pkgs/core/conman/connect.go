package conman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
)

// errPasswordUsed stops a second sign-in try with the same password, so one
// wrong password costs one failed login and not two.
var errPasswordUsed = pkgman.Errors_New("the password was already tried")

// connect signs in to the host. The time limit covers the whole sign-in.
// Cancelling ctx stops it at once. After an error nothing is left open.
func (r *SSHRunner) connect(ctx pkgman.Context_Context, target models.Target, creds models.Credentials) (*pkgman.SSH_Client, models.HostStatus, *models.AppError) {
	port := target.Port
	if port == 0 {
		port = r.conf.DefaultPort
	}
	addr := pkgman.Net_JoinHostPort(target.Host, pkgman.Strconv_Itoa(port))

	auth, err := r.authMethods(creds)
	if err != nil {
		return nil, models.StatusAuthFailed, err
	}
	algos, err := r.hosts.algorithms(addr)
	if err != nil {
		return nil, models.StatusHostKeyFailed, err
	}

	limit := r.conf.ConnectTimeoutSec
	dialCtx, stop := pkgman.Context_WithTimeout(ctx, pkgman.Time_Duration(limit)*pkgman.Time_Second)
	defer stop()

	// Explains a failed step. Why the time ran out matters more than the
	// network error it caused.
	failed := func(cause error) (*pkgman.SSH_Client, models.HostStatus, *models.AppError) {
		if ctx.Err() != nil {
			return nil, models.StatusCancelled, nil
		}
		errman.Debug("connect to " + addr + ": " + cause.Error())
		if dialCtx.Err() != nil {
			return nil, models.StatusTimeout, models.NewAppError("conman.conn_timeout", nil).
				With("host", addr).With("limit", pkgman.Strconv_Itoa(limit))
		}
		status, err := explain(cause, addr)
		return nil, status, err
	}

	var dialer pkgman.Net_Dialer
	conn, dialErr := dialer.DialContext(dialCtx, "tcp", addr)
	if dialErr != nil {
		return failed(dialErr)
	}
	signedIn := false
	defer func() {
		if !signedIn {
			conn.Close()
		}
	}()
	// The sign-in knows nothing about ctx. Closing the connection ends it.
	unwatch := pkgman.Context_AfterFunc(dialCtx, func() { conn.Close() })
	defer unwatch()

	var keyErr *models.AppError
	sshConn, chans, reqs, loginErr := pkgman.SSH_NewClientConn(conn, addr, &pkgman.SSH_ClientConfig{
		User:              creds.SSHUsername,
		Auth:              auth,
		HostKeyAlgorithms: algos,
		HostKeyCallback: func(_ string, remote pkgman.Net_Addr, key pkgman.SSH_PublicKey) error {
			if keyErr = r.hosts.check(addr, remote, key); keyErr != nil {
				return keyErr
			}
			return nil
		},
	})
	if keyErr != nil {
		return nil, models.StatusHostKeyFailed, keyErr
	}
	if loginErr != nil {
		return failed(loginErr)
	}
	if !unwatch() {
		return failed(dialCtx.Err()) // time ran out just as the sign-in ended
	}
	signedIn = true
	return pkgman.SSH_NewClient(sshConn, chans, reqs), models.StatusOK, nil
}

// explain picks the message for a failed connection or sign-in.
func explain(cause error, addr string) (models.HostStatus, *models.AppError) {
	switch {
	case tooManyFiles(cause):
		return models.StatusConnectFailed, models.NewAppError("conman.too_many_files", nil)
	case pkgman.Errors_Is(cause, pkgman.Syscall_ECONNREFUSED):
		return models.StatusConnectFailed, models.NewAppError("conman.conn_refused", nil).With("host", addr)
	case pkgman.Errors_Is(cause, errPasswordUsed),
		pkgman.Strings_Contains(cause.Error(), "unable to authenticate"),
		pkgman.Strings_Contains(cause.Error(), "authentication failures"):
		return models.StatusAuthFailed, models.NewAppError("conman.user_access", nil)
	}
	return models.StatusConnectFailed, models.NewAppError("conman.host_unreachable", cause)
}

// tooManyFiles reports whether err means no more files can be opened. A failed
// name lookup hides that reason, so then it tries to open one.
func tooManyFiles(err error) bool {
	var lookup *pkgman.Net_DNSError
	if pkgman.Errors_As(err, &lookup) {
		f, openErr := pkgman.OS_OpenFile("/dev/null", pkgman.OS_O_RDWR, 0)
		if openErr == nil {
			f.Close()
			return false
		}
		err = openErr
	}
	return pkgman.Errors_Is(err, pkgman.Syscall_EMFILE) || pkgman.Errors_Is(err, pkgman.Syscall_ENFILE)
}

// authMethods lists the ways to sign in, in the order they are tried.
func (r *SSHRunner) authMethods(creds models.Credentials) ([]pkgman.SSH_AuthMethod, *models.AppError) {
	var methods []pkgman.SSH_AuthMethod
	if creds.AuthMode == models.AuthKey || creds.AuthMode == models.AuthBoth {
		signers, err := r.signers(creds)
		if err != nil {
			return nil, err
		}
		methods = append(methods, pkgman.SSH_PublicKeys(signers...))
	}
	if creds.AuthMode == models.AuthPassword || creds.AuthMode == models.AuthBoth {
		used := false
		password := func() (string, error) {
			if used {
				return "", errPasswordUsed
			}
			used = true
			return string(creds.Password.Bytes()), nil
		}
		methods = append(methods, pkgman.SSH_PasswordCallback(password),
			// Some servers ask for the password as a question instead.
			pkgman.SSH_KeyboardInteractive(func(_, _ string, questions []string, shown []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					if shown[i] {
						continue // not a password question
					}
					answer, err := password()
					if err != nil {
						return nil, err
					}
					answers[i] = answer
				}
				return answers, nil
			}))
	}
	return methods, nil
}

// signers loads the private key, and the certificate if there is one. They
// are kept for the run, as opening a key with a passphrase is slow on purpose.
func (r *SSHRunner) signers(creds models.Credentials) ([]pkgman.SSH_Signer, *models.AppError) {
	r.keysLock.Lock()
	defer r.keysLock.Unlock()
	id := creds.KeyFile + "\n" + creds.CertFile
	if known, ok := r.keys[id]; ok {
		return known, nil
	}

	bad := func(cause error) ([]pkgman.SSH_Signer, *models.AppError) {
		errman.Debug("ssh key: " + cause.Error())
		if tooManyFiles(cause) {
			return nil, models.NewAppError("conman.too_many_files", nil)
		}
		return nil, models.NewAppError("conman.ssh_key_bad", cause).With("account", creds.Account)
	}

	pem, err := pkgman.OS_ReadFile(creds.KeyFile)
	if err != nil {
		return bad(err)
	}
	var signer pkgman.SSH_Signer
	if creds.Passphrase.Empty() {
		signer, err = pkgman.SSH_ParsePrivateKey(pem)
	} else {
		signer, err = pkgman.SSH_ParsePrivateKeyWithPassphrase(pem, creds.Passphrase.Bytes())
	}
	if err != nil {
		return bad(err)
	}

	signers := []pkgman.SSH_Signer{signer}
	if creds.CertFile != "" {
		line, err := pkgman.OS_ReadFile(creds.CertFile)
		if err != nil {
			return bad(err)
		}
		key, _, _, _, err := pkgman.SSH_ParseAuthorizedKey(line)
		if err != nil {
			return bad(err)
		}
		cert, ok := key.(*pkgman.SSH_Certificate)
		if !ok {
			return bad(pkgman.Errors_New("the certificate file holds no certificate"))
		}
		certSigner, err := pkgman.SSH_NewCertSigner(cert, signer)
		if err != nil {
			return bad(err)
		}
		signers = []pkgman.SSH_Signer{certSigner, signer}
	}
	r.keys[id] = signers
	return signers, nil
}

// KeyNeedsPassphrase reports whether the private key file is locked with a
// passphrase.
func KeyNeedsPassphrase(file string) bool {
	pem, err := pkgman.OS_ReadFile(file)
	if err != nil {
		return false
	}
	_, err = pkgman.SSH_ParsePrivateKey(pem)
	var missing *pkgman.SSH_PassphraseMissingError
	return pkgman.Errors_As(err, &missing)
}
