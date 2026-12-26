package tools

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// The local DB integrity record: the verified manifest and its signature,
// kept in the state folder.

// WriteDBRecord saves the manifest and signature in dir. The folder gets
// dirMode and each file gets fileMode, each replaced atomically. If the second
// file cannot be written, the first is put back as it was.
func WriteDBRecord(dir string, manifest, sig []byte, dirMode, fileMode pkgman.IO_fs_FileMode) error {
	if err := EnsureDir(dir, dirMode); err != nil {
		return err
	}
	manifestPath := pkgman.Path_filepath_Join(dir, models.DBManifestFile)
	old, oldErr := pkgman.OS_ReadFile(manifestPath)

	if err := WriteFileAtomic(manifestPath, manifest, fileMode); err != nil {
		return err
	}
	if err := WriteFileAtomic(pkgman.Path_filepath_Join(dir, models.DBManifestSigFile), sig, fileMode); err != nil {
		if oldErr == nil {
			WriteFileAtomic(manifestPath, old, fileMode)
		} else {
			pkgman.OS_Remove(manifestPath)
		}
		return err
	}
	return nil
}

// ReadDBRecord reads the record from dir. A missing file gives an error that
// wraps IO_fs_ErrNotExist.
func ReadDBRecord(dir string) (manifest, sig []byte, err error) {
	if manifest, err = pkgman.OS_ReadFile(pkgman.Path_filepath_Join(dir, models.DBManifestFile)); err != nil {
		return nil, nil, err
	}
	if sig, err = pkgman.OS_ReadFile(pkgman.Path_filepath_Join(dir, models.DBManifestSigFile)); err != nil {
		return nil, nil, err
	}
	return manifest, sig, nil
}

// RecordBackup is a copy of the record files taken before they are replaced.
type RecordBackup struct {
	files map[string][]byte // name -> contents; a missing file is left out
}

// BackupDBRecord keeps a copy of each record file in dir, so a failed move
// can put them back.
func BackupDBRecord(dir string) RecordBackup {
	b := RecordBackup{files: map[string][]byte{}}
	for _, name := range []string{models.DBManifestFile, models.DBManifestSigFile} {
		if data, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(dir, name)); err == nil {
			b.files[name] = data
		}
	}
	return b
}

// RestoreDBRecord puts the backed-up record files back, and removes those
// that were not there before.
func RestoreDBRecord(dir string, b RecordBackup, fileMode pkgman.IO_fs_FileMode) error {
	var first error
	for _, name := range []string{models.DBManifestFile, models.DBManifestSigFile} {
		path := pkgman.Path_filepath_Join(dir, name)
		if data, ok := b.files[name]; ok {
			if err := WriteFileAtomic(path, data, fileMode); err != nil && first == nil {
				first = err
			}
			continue
		}
		pkgman.OS_Remove(path)
	}
	return first
}

// CheckDBRecord checks the managed DB files in dbDir against the signed
// record in stateDir: the signature must verify with one of keys, and every
// listed file must be there with the listed SHA-256.
func CheckDBRecord(stateDir, dbDir string, managed, keys []string) *models.AppError {
	manifest, sig, err := ReadDBRecord(stateDir)
	if pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		return models.NewAppError("dbman.integrity_record_missing", nil).With("dir", stateDir)
	}
	if err != nil {
		return models.NewAppError("dbman.integrity_record_bad", err).With("dir", stateDir)
	}
	if err := VerifyDetached(keys, manifest, sig); err != nil {
		return models.NewAppError("dbman.integrity_record_bad", pkgman.Errors_New("the signature does not verify")).With("dir", stateDir)
	}
	m, perr := models.ParseDBManifest(manifest, managed)
	if perr != nil {
		return models.NewAppError("dbman.integrity_record_bad", perr).With("dir", stateDir)
	}
	for _, name := range managed {
		sum, err := FileSHA256(pkgman.Path_filepath_Join(dbDir, name))
		if err != nil || sum != m.Files[name] {
			return models.NewAppError("dbman.integrity_failed", err).With("file", name)
		}
	}
	return nil
}
