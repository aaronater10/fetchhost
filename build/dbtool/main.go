// Command dbtool checks and signs a DB folder. The DB repo's workflows run it
// from the project folder.
//
//	dbtool check <db folder>     check it the way the app does
//	dbtool sign <db folder>      check, then write db.manifest and db.manifest.sig
//	dbtool version <db folder>   check, then print the DB version
//	dbtool step <db folder> <old fetchhost.fhdb>
//	                             check the DB version is one step above the
//	                             old file's (an empty file: no DB before)
//
// sign reads the private key from FH_DB_SIGNING_KEY.
package main

import (
	"fetchhost/build/signkit"
	"fetchhost/build/version"
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/argman"
	"fetchhost/pkgs/core/boot"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

const (
	keyEnv   = "FH_DB_SIGNING_KEY"
	confPath = "conf/fetchhost.conf"
)

func main() {
	pkgman.OS_Exit(signkit.Main("dbtool", run))
}

func run(args []string, out pkgman.IO_Writer) error {
	if len(args) != 2 && !(len(args) == 3 && args[0] == "step") {
		return usage()
	}
	conf, err := pkgman.OS_ReadFile(confPath)
	if err != nil {
		return pkgman.Errors_New("run dbtool from the fetchhost project folder: " + err.Error())
	}
	c, cerr := boot.ParseConf(conf)
	if cerr != nil {
		return cerr
	}
	dir := args[1]
	switch args[0] {
	case "step":
		if len(args) != 3 {
			return usage()
		}
		old, err := pkgman.OS_ReadFile(args[2])
		if err != nil {
			return err
		}
		db, err := check(dir, c)
		if err != nil {
			return err
		}
		return checkStep(db.version, old, out)
	case "check":
		db, err := check(dir, c)
		if err != nil {
			return err
		}
		pkgman.Fmt_Fprintln(out, "OK: DB "+db.version+", for fetchhost "+db.minApp+" or newer")
		return nil
	case "version":
		db, err := check(dir, c)
		if err != nil {
			return err
		}
		pkgman.Fmt_Fprintln(out, db.version)
		return nil
	case "sign":
		if err := signkit.CheckKeys("tools/sigkeys.go", tools.DBPublicKeys); err != nil {
			return err
		}
		key, err := signkit.KeyFromEnv(keyEnv)
		if err != nil {
			return err
		}
		return sign(dir, c, key, tools.DBPublicKeys, out)
	}
	return usage()
}

func usage() error {
	return pkgman.Errors_New("usage: dbtool check <db folder> | sign <db folder> | version <db folder> | step <db folder> <old fetchhost.fhdb>")
}

// checkStep refuses a DB version that is not one step above the old file's.
func checkStep(newVersion string, old []byte, out pkgman.IO_Writer) error {
	want, err := version.Parse(newVersion)
	if err != nil {
		return err
	}
	if len(old) == 0 {
		if newVersion != version.First {
			return pkgman.Errors_New("there was no DB before, so fetchhost_db_version must be " + version.First)
		}
		pkgman.Fmt_Fprintln(out, "OK: first DB version "+newVersion)
		return nil
	}
	h, herr := models.ParseDBHeader(old)
	if herr != nil {
		return herr.With("file", "fetchhost.fhdb before this change")
	}
	before, err := version.Parse(h.ContentVersion)
	if err != nil {
		return err
	}
	if err := version.CheckStep(before, want); err != nil {
		return pkgman.Errors_New("raise fetchhost_db_version by one step for every DB change: " + err.Error())
	}
	pkgman.Fmt_Fprintln(out, "OK: DB version "+before.String()+" to "+newVersion)
	return nil
}

// checkedDB is a DB folder that passed.
type checkedDB struct {
	files   map[string][]byte // managed files by name
	version string            // fetchhost_db_version, the release number
	minApp  string
}

// check loads the folder with the app's own rules, the danger check
// included. The custom files are templates, so they must load cleanly too.
func check(dir string, c models.Conf) (*checkedDB, error) {
	names := c.General.Files
	managed := dbman.ManagedNames(names)
	for _, name := range append([]string{names.CustomCommands, names.CustomOSLinux}, managed...) {
		info, err := pkgman.OS_Lstat(pkgman.Path_filepath_Join(dir, name))
		if err != nil {
			return nil, pkgman.Errors_New(name + " is missing")
		}
		if !info.Mode().IsRegular() {
			return nil, pkgman.Errors_New(name + " is not a plain file")
		}
	}
	db, err := dbman.Load(dbman.Options{
		DBDir:      dir,
		CustomDir:  dir,
		LoadCustom: true,
		Files:      names,
		Platform:   c.General.DefaultOS,
		AppVersion: models.DevAppVersion, // min_app_version is shown, not enforced
		Schema:     c.General.SupportedDBSchema,
		Internal:   argman.ReservedNames(),
	})
	if err != nil {
		return nil, err
	}
	for _, w := range db.Warnings {
		return nil, w
	}

	out := &checkedDB{files: map[string][]byte{}}
	for _, name := range managed {
		data, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(dir, name))
		if err != nil {
			return nil, err
		}
		out.files[name] = data
		h, herr := models.ParseDBHeader(data)
		if herr != nil {
			return nil, herr
		}
		if name == names.Commands {
			out.version = h.ContentVersion
		}
		if out.minApp == "" || pkgman.Semver_Compare("v"+h.MinAppVersion, "v"+out.minApp) > 0 {
			out.minApp = h.MinAppVersion
		}
	}
	if v := "v" + out.version; pkgman.Semver_Canonical(v) != v || pkgman.Semver_Prerelease(v) != "" {
		return nil, pkgman.Errors_New(names.Commands + ": the DB version must be X.Y.Z, because it becomes the release tag")
	}
	return out, nil
}

// sign writes the manifest and its signature, then checks the folder as an
// installed app would.
func sign(dir string, c models.Conf, key pkgman.Crypto_ed25519_PrivateKey, trusted []string, out pkgman.IO_Writer) error {
	db, err := check(dir, c)
	if err != nil {
		return err
	}
	m := models.DBManifest{ManifestVersion: 1, DBVersion: db.version, Files: map[string]string{}}
	for name, data := range db.files {
		m.Files[name] = tools.SHA256Hex(data)
	}
	manifest, err := pkgman.JSON_MarshalIndent(m, "", "    ")
	if err != nil {
		return err
	}
	manifest = append(manifest, '\n')
	sig, err := signkit.Sign(key, manifest, trusted)
	if err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{models.DBManifestFile, manifest}, {models.DBManifestSigFile, sig}} {
		if err := tools.WriteFileAtomic(pkgman.Path_filepath_Join(dir, f.name), f.data, 0o644); err != nil {
			return err
		}
	}
	if err := tools.CheckDBRecord(dir, dir, dbman.ManagedNames(c.General.Files), trusted); err != nil {
		return err
	}
	pkgman.Fmt_Fprintln(out, "signed DB "+db.version)
	return nil
}
