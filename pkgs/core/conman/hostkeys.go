package conman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
)

// hostKeys checks server keys against the known_hosts file. The file is read
// once per run. Keys accepted during the run are kept in accepted.
type hostKeys struct {
	policy string
	file   string

	lock     pkgman.Sync_Mutex
	loaded   bool
	loadErr  *models.AppError
	known    pkgman.SSH_HostKeyCallback
	accepted map[string]string // address -> key
}

// algorithms lists the key types to ask addr for. Types already known for it
// come first: a server has several keys, and another one looks like a change.
func (h *hostKeys) algorithms(addr string) ([]string, *models.AppError) {
	if h.policy == models.HostKeyAcceptAll {
		return nil, nil // the library's own order
	}
	h.lock.Lock()
	defer h.lock.Unlock()
	if err := h.load(); err != nil {
		return nil, err
	}

	// A key that matches nothing makes the check list the ones it knows.
	var wrong *pkgman.SSH_knownhosts_KeyError
	if !pkgman.Errors_As(h.known(addr, noAddr{}, noKey{}), &wrong) {
		return nil, nil
	}
	var algos []string
	for _, k := range wrong.Want {
		if t := k.Key.Type(); t == pkgman.SSH_KeyAlgoRSA {
			algos = append(algos, pkgman.SSH_CertAlgoRSASHA256, pkgman.SSH_CertAlgoRSASHA512,
				pkgman.SSH_KeyAlgoRSASHA256, pkgman.SSH_KeyAlgoRSASHA512)
		} else {
			algos = append(algos, t+"-cert-v01@openssh.com", t)
		}
	}
	return append(algos, pkgman.SSH_SupportedAlgorithms().HostKeys...), nil
}

// check decides whether to trust the key addr sent.
func (h *hostKeys) check(addr string, remote pkgman.Net_Addr, key pkgman.SSH_PublicKey) *models.AppError {
	if h.policy == models.HostKeyAcceptAll {
		return nil
	}
	h.lock.Lock()
	defer h.lock.Unlock()

	err := h.known(addr, remote, key)
	if cert, ok := key.(*pkgman.SSH_Certificate); ok && err != nil {
		// Not signed by an authority in the file. Check the key inside.
		key = cert.Key
		err = h.known(addr, remote, key)
	}
	if err == nil {
		return nil
	}

	fail := func(id string) *models.AppError {
		return models.NewAppError(id, nil).With("host", addr).With("known_hosts", h.file)
	}
	var revoked *pkgman.SSH_knownhosts_RevokedError
	if pkgman.Errors_As(err, &revoked) {
		return fail("conman.host_key_revoked")
	}
	var wrong *pkgman.SSH_knownhosts_KeyError
	if !pkgman.Errors_As(err, &wrong) || len(wrong.Want) > 0 {
		return fail("conman.host_key_changed")
	}
	if seen, ok := h.accepted[addr]; ok {
		if seen != string(key.Marshal()) {
			return fail("conman.host_key_changed")
		}
		return nil
	}
	if h.policy != models.HostKeyAcceptNew {
		return fail("conman.host_key_unknown")
	}
	if saveErr := h.save(addr, key); saveErr != nil {
		errman.Debug("known_hosts: " + saveErr.Error())
		return fail("conman.known_hosts_bad")
	}
	h.accepted[addr] = string(key.Marshal())
	return nil
}

// load reads the file the first time. A missing file knows no hosts.
func (h *hostKeys) load() *models.AppError {
	if h.loaded {
		return h.loadErr
	}
	h.loaded = true
	h.accepted = map[string]string{}

	file, err := homePath(h.file)
	if err == nil {
		h.file = file
		h.known, err = pkgman.SSH_knownhosts_New(file)
		if pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
			h.known, err = pkgman.SSH_knownhosts_New()
		}
	}
	if err != nil {
		errman.Debug("known_hosts: " + err.Error())
		h.loadErr = models.NewAppError("conman.known_hosts_bad", err).With("known_hosts", h.file)
	}
	return h.loadErr
}

// save adds the key to the end of the file.
func (h *hostKeys) save(addr string, key pkgman.SSH_PublicKey) error {
	if err := pkgman.OS_MkdirAll(pkgman.Path_filepath_Dir(h.file), 0o700); err != nil {
		return err
	}
	f, err := pkgman.OS_OpenFile(h.file, pkgman.OS_O_RDWR|pkgman.OS_O_CREATE|pkgman.OS_O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	line := pkgman.SSH_knownhosts_Line([]string{addr}, key) + "\n"
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			line = "\n" + line // do not join the last line
		}
	}
	_, err = f.WriteString(line)
	return err
}

// homePath turns a leading "~/" into the home folder.
func homePath(path string) (string, error) {
	if !pkgman.Strings_HasPrefix(path, "~/") {
		return path, nil
	}
	home, err := pkgman.OS_UserHomeDir()
	if err != nil {
		return "", err
	}
	return pkgman.Path_filepath_Join(home, path[2:]), nil
}

// noKey is a key no host has, and noAddr an address for asking about it.
type noKey struct{}

func (noKey) Type() string    { return "none" }
func (noKey) Marshal() []byte { return nil }
func (noKey) Verify(_ []byte, _ *pkgman.SSH_Signature) error {
	return pkgman.Errors_New("not a real key")
}

type noAddr struct{}

func (noAddr) Network() string { return "tcp" }
func (noAddr) String() string  { return "0.0.0.0:22" }
