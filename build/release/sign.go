package main

import (
	"fetchhost/build/signkit"
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// maxUnpacked matches the largest release the app accepts.
const maxUnpacked = 100 << 20

// sign writes the checksum list of a built release and its signature, then
// checks them the way the app does.
func sign(version, dir string, key pkgman.Crypto_ed25519_PrivateKey, trusted []string, out pkgman.IO_Writer) error {
	names, err := releaseFiles(version, dir)
	if err != nil {
		return err
	}
	list := ""
	for _, name := range names {
		sum, err := tools.FileSHA256(pkgman.Path_filepath_Join(dir, name))
		if err != nil {
			return err
		}
		list += sum + "  " + name + "\n"
	}
	sig, err := signkit.Sign(key, []byte(list), trusted)
	if err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{models.AppSumsFile, []byte(list)}, {models.AppSumsSigFile, sig}} {
		if err := pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, f.name), f.data, 0o644); err != nil {
			return err
		}
	}
	if err := verify(dir, trusted); err != nil {
		return err
	}
	pkgman.Fmt_Fprintln(out, "signed "+pkgman.Strconv_Itoa(len(names))+" files of "+version)
	return nil
}

// releaseFiles lists the files to sign, A to Z. The folder must hold exactly
// the four archives and breaking.json, each one usable by the app.
func releaseFiles(version, dir string) ([]string, error) {
	if !validVersion(version) {
		return nil, pkgman.Errors_New(pkgman.Strconv_Quote(version) + " is not a version such as 0.2.0")
	}
	want := map[string]bool{models.AppBreakingFile: true}
	for _, t := range targets {
		want[models.AppArchiveName(version, t.goos, t.goarch)] = true
	}
	entries, err := pkgman.OS_ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !want[e.Name()] || !e.Type().IsRegular() {
			return nil, pkgman.Errors_New(e.Name() + " does not belong in a release that is not signed yet")
		}
		names = append(names, e.Name())
	}
	if len(names) != len(want) {
		return nil, pkgman.Errors_New("the release needs four archives and " + models.AppBreakingFile)
	}
	pkgman.Sort_Strings(names)

	info, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(dir, models.AppBreakingFile))
	if err != nil {
		return nil, err
	}
	if _, err := models.ParseBreaking(info); err != nil {
		return nil, err
	}
	for _, name := range names {
		if name == models.AppBreakingFile {
			continue
		}
		if err := checkArchive(pkgman.Path_filepath_Join(dir, name)); err != nil {
			return nil, pkgman.Errors_New(name + ": " + signkit.Text(err))
		}
	}
	return names, nil
}

// checkArchive unpacks an archive with the app's own extractor.
func checkArchive(path string) error {
	work, err := pkgman.OS_MkdirTemp("", "fh-release-")
	if err != nil {
		return err
	}
	defer pkgman.OS_RemoveAll(work)
	rules := tools.ExtractRules{
		Files:    map[string]pkgman.IO_fs_FileMode{binaryName: 0o755, licenseName: 0o644},
		MaxBytes: maxUnpacked,
	}
	if err := tools.ExtractTarGz(path, work, rules); err != nil { // it also needs both files
		return err
	}
	return nil
}

// verify reads the signed release back and checks it as the app would.
func verify(dir string, trusted []string) error {
	list, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(dir, models.AppSumsFile))
	if err != nil {
		return err
	}
	sig, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(dir, models.AppSumsSigFile))
	if err != nil {
		return err
	}
	if err := tools.VerifyDetached(trusted, list, sig); err != nil {
		return err
	}
	sums, perr := models.ParseSHA256Sums(list)
	if perr != nil {
		return perr
	}
	if len(sums) != len(targets)+1 {
		return pkgman.Errors_New(models.AppSumsFile + " does not list every file")
	}
	for name, want := range sums {
		got, err := tools.FileSHA256(pkgman.Path_filepath_Join(dir, name))
		if err != nil {
			return err
		}
		if got != want {
			return pkgman.Errors_New(name + " does not match " + models.AppSumsFile)
		}
	}
	return nil
}
