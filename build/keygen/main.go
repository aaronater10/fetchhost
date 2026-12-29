// Command keygen makes one ed25519 signing key pair. The private key goes to
// a new file only you can read; only the public key is printed.
//
//	go run ./build/keygen <new file for the private key>
package main

import (
	"fetchhost/build/signkit"
	"fetchhost/pkgs"
)

func main() {
	pkgman.OS_Exit(signkit.Main("keygen", run))
}

func run(args []string, out pkgman.IO_Writer) error {
	if len(args) != 1 || pkgman.Strings_HasPrefix(args[0], "-") {
		return pkgman.Errors_New("usage: keygen <new file for the private key>")
	}
	path, err := pkgman.Path_filepath_Abs(args[0])
	if err != nil {
		return err
	}
	dir, err := pkgman.Path_filepath_EvalSymlinks(pkgman.Path_filepath_Dir(path))
	if err != nil {
		return pkgman.Errors_New("the folder for the private key does not exist: " + pkgman.Path_filepath_Dir(path))
	}
	if repo := repoAbove(dir); repo != "" {
		return pkgman.Errors_New("the private key may not be kept inside a git repo: " + repo)
	}

	pub, priv, err := pkgman.Crypto_ed25519_GenerateKey(nil)
	if err != nil {
		return err
	}
	if err := save(pkgman.Path_filepath_Join(dir, pkgman.Path_filepath_Base(path)), signkit.EncodeSeed(priv)+"\n"); err != nil {
		return err
	}
	pkgman.Fmt_Fprintln(out, signkit.Encode(pub))
	return nil
}

// repoAbove returns the git repo that dir is in, or "".
func repoAbove(dir string) string {
	for {
		if isRepo(pkgman.Path_filepath_Join(dir, ".git")) {
			return dir
		}
		up := pkgman.Path_filepath_Dir(dir)
		if up == dir {
			return ""
		}
		dir = up
	}
}

// isRepo tells if path, named .git, is there and is not just an empty folder.
// Git does not see an empty one as a repo either.
func isRepo(path string) bool {
	info, err := pkgman.OS_Lstat(path)
	if err != nil {
		return false
	}
	if !info.IsDir() {
		return true
	}
	entries, err := pkgman.OS_ReadDir(path)
	return err != nil || len(entries) > 0
}

// save writes a new file with mode 0600. It never replaces one.
func save(path, text string) error {
	f, err := pkgman.OS_OpenFile(path, pkgman.OS_O_WRONLY|pkgman.OS_O_CREATE|pkgman.OS_O_EXCL, 0o600)
	if pkgman.Errors_Is(err, pkgman.IO_fs_ErrExist) {
		return pkgman.Errors_New("the file exists already and is not replaced: " + path)
	}
	if err != nil {
		return err
	}
	_, err = f.Write([]byte(text))
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		pkgman.OS_Remove(path)
	}
	return err
}
