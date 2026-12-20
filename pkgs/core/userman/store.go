// Package userman keeps the user's settings, accounts, account keys and
// encrypted secrets.
package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// Store reads and writes one user's settings file and account keys.
type Store struct {
	ConfFile string      // user.conf
	KeysDir  string      // folder of the account keys
	Conf     models.Conf // app conf, for defaults and limits

	DirMode  pkgman.IO_fs_FileMode
	FileMode pkgman.IO_fs_FileMode
	KeyMode  pkgman.IO_fs_FileMode
}

// ValidName reports whether name is an allowed account name: 1 to 32 of
// A-Z a-z 0-9 . _ -, not starting with . or -.
func ValidName(name string) bool {
	if len(name) == 0 || len(name) > 32 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_':
		case (c == '.' || c == '-') && i > 0:
		default:
			return false
		}
	}
	return true
}

func checkName(name string) error {
	if !ValidName(name) {
		return models.NewAppError("userman.account_name_bad", nil).With("account", quoteName(name))
	}
	return nil
}

// quoteName shows a name safely in a message, cut if very long.
func quoteName(name string) string {
	if len(name) > 64 {
		name = name[:64] + "..."
	}
	return pkgman.Strconv_Quote(name)
}
