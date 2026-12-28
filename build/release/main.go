// Command release makes an app release: it checks the tag, builds the four
// archives and signs the checksum list. Run it from the project folder.
//
//	release check <tag> <file>      check the tag against the published tags in
//	                                file (one on each line), print what it is
//	release build <version> <dir>   build the archives into a new folder
//	release sign <version> <dir>    write SHA256SUMS and SHA256SUMS.sig there
//
// sign reads the private key from FH_APP_SIGNING_KEY.
package main

import (
	"fetchhost/build/signkit"
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/tools"
)

const keyEnv = "FH_APP_SIGNING_KEY"

func main() {
	pkgman.OS_Exit(signkit.Main("release", run))
}

func run(args []string, out pkgman.IO_Writer) error {
	switch {
	case len(args) == 3 && args[0] == "check":
		published, err := pkgman.OS_ReadFile(args[2])
		if err != nil {
			return err
		}
		return check(args[1], pkgman.Strings_Split(string(published), "\n"), tools.AppPublicKeys, tools.DBPublicKeys, out)
	case len(args) == 3 && args[0] == "build":
		return build(args[1], args[2], goBuild{}, out)
	case len(args) == 3 && args[0] == "sign":
		// Checked before the key is read, and again here because sign can be
		// run on its own.
		if err := checkKeys(tools.AppPublicKeys, tools.DBPublicKeys); err != nil {
			return err
		}
		key, err := signkit.KeyFromEnv(keyEnv)
		if err != nil {
			return err
		}
		return sign(args[1], args[2], key, tools.AppPublicKeys, out)
	}
	return pkgman.Errors_New("usage: release check <tag> <file> | build <version> <dir> | sign <version> <dir>")
}

// check refuses a tag or key list that may not be released. It prints lines
// a workflow can add to its outputs.
func check(tag string, published []string, appKeys, dbKeys []string, out pkgman.IO_Writer) error {
	version, ok := pkgman.Strings_CutPrefix(tag, "v")
	if !ok || !validVersion(version) {
		return pkgman.Errors_New("the tag " + pkgman.Strconv_Quote(tag) + " is not vX.Y.Z or vX.Y.Z-dev.N")
	}
	if err := checkKeys(appKeys, dbKeys); err != nil {
		return err
	}
	s, err := nextStep(version, published)
	if err != nil {
		return err
	}
	pkgman.Fmt_Fprintln(out, "version="+version)
	pkgman.Fmt_Fprintln(out, "prerelease="+pkgman.Strconv_FormatBool(pkgman.Semver_Prerelease(tag) != ""))
	pkgman.Fmt_Fprintln(out, "branch="+s.branch)
	pkgman.Fmt_Fprintln(out, "older="+pkgman.Strconv_FormatBool(s.older))
	pkgman.Fmt_Fprintln(out, "newest="+s.newest)
	pkgman.Fmt_Fprintln(out, "after="+s.after)
	pkgman.Fmt_Fprintln(out, "before="+s.before)
	return nil
}

func checkKeys(appKeys, dbKeys []string) error {
	if err := signkit.CheckKeys("tools/appkeys.go", appKeys); err != nil {
		return err
	}
	return signkit.CheckKeys("tools/sigkeys.go", dbKeys)
}

func validVersion(v string) bool {
	return pkgman.Semver_IsValid("v"+v) && pkgman.Semver_Canonical("v"+v) == "v"+v
}
