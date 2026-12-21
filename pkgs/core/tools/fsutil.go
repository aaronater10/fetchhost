package tools

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// EnsureDir creates the folder and any missing parents, then sets the folder
// itself to mode. Parents that already exist are left as they are.
func EnsureDir(path string, mode pkgman.IO_fs_FileMode) error {
	if err := pkgman.OS_MkdirAll(path, mode); err != nil {
		return folderError(path, err)
	}
	st, err := pkgman.OS_Stat(path)
	if err != nil {
		return folderError(path, err)
	}
	if !st.IsDir() {
		return folderError(path, pkgman.Errors_New("not a folder"))
	}
	if st.Mode().Perm() != mode {
		if err := pkgman.OS_Chmod(path, mode); err != nil {
			return folderError(path, err)
		}
	}
	return nil
}

// FixModes walks root and sets every folder to dirMode. Files only ever lose
// bits: a file keeps no more than fileMode. Links are not followed.
func FixModes(root string, dirMode, fileMode pkgman.IO_fs_FileMode) error {
	real, err := pkgman.Path_filepath_EvalSymlinks(root)
	if err != nil {
		return folderError(root, err)
	}
	var bad error
	walkErr := pkgman.Path_filepath_WalkDir(real, func(path string, d pkgman.IO_fs_DirEntry, err error) error {
		if err != nil {
			bad = folderError(path, err)
			return err
		}
		if d.Type()&pkgman.IO_fs_ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			bad = folderError(path, err)
			return err
		}
		perm := info.Mode().Perm()
		var want pkgman.IO_fs_FileMode
		switch {
		case d.IsDir():
			want = dirMode
		case info.Mode().IsRegular():
			want = perm & fileMode
		default:
			return nil
		}
		if perm != want {
			if err := pkgman.OS_Chmod(path, want); err != nil {
				bad = folderError(path, err)
				return err
			}
		}
		return nil
	})
	if bad != nil {
		return bad
	}
	if walkErr != nil {
		return folderError(real, walkErr)
	}
	return nil
}

// WriteFileAtomic replaces path with data. The data goes to a temporary file
// in the same folder, is flushed to disk, gets exactly mode, and is then
// renamed over path. Readers see the old file or the new one, never a part.
// On an error the old file is untouched and the temporary file is removed.
func WriteFileAtomic(path string, data []byte, mode pkgman.IO_fs_FileMode) error {
	dir, base := pkgman.Path_filepath_Dir(path), pkgman.Path_filepath_Base(path)
	tmp, err := pkgman.OS_CreateTemp(dir, "."+base+".tmp-*")
	if err != nil {
		return writeError(path, err)
	}
	tmpName := tmp.Name()
	done := false
	defer func() {
		if !done {
			tmp.Close()
			pkgman.OS_Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return writeError(path, err)
	}
	// Chmod on the open file is not changed by the umask.
	if err := tmp.Chmod(mode); err != nil {
		return writeError(path, err)
	}
	if err := tmp.Sync(); err != nil {
		return writeError(path, err)
	}
	if err := tmp.Close(); err != nil {
		return writeError(path, err)
	}
	if err := pkgman.OS_Rename(tmpName, path); err != nil {
		return writeError(path, err)
	}
	done = true
	syncDir(dir)
	return nil
}

// FileSHA256 returns the SHA-256 of a file's contents, in lowercase hex.
func FileSHA256(path string) (string, error) {
	f, err := pkgman.OS_Open(path)
	if err != nil {
		return "", readError(path, err)
	}
	defer f.Close()
	h := pkgman.Crypto_sha256_New()
	if _, err := pkgman.IO_Copy(h, f); err != nil {
		return "", readError(path, err)
	}
	return pkgman.Encoding_hex_EncodeToString(h.Sum(nil)), nil
}

// ReplaceSymlink points link at target. A new link is made under a temporary
// name and renamed over the old one, so link always exists.
func ReplaceSymlink(link, target string) error {
	dir, base := pkgman.Path_filepath_Dir(link), pkgman.Path_filepath_Base(link)
	tmp := pkgman.Path_filepath_Join(dir, "."+base+".tmp-"+pkgman.Crypto_rand_Text())
	if err := pkgman.OS_Symlink(target, tmp); err != nil {
		return linkError(link, err)
	}
	if err := pkgman.OS_Rename(tmp, link); err != nil {
		pkgman.OS_Remove(tmp)
		return linkError(link, err)
	}
	syncDir(dir)
	return nil
}

// syncDir flushes a folder so a rename in it survives a power cut. It is best
// effort: the rename has already happened.
func syncDir(dir string) {
	if d, err := pkgman.OS_Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
}

func folderError(path string, cause error) error {
	return models.NewAppError("tools.folder_bad", cause).With("path", path)
}

func writeError(path string, cause error) error {
	return models.NewAppError("tools.file_write", cause).With("path", path)
}

func readError(path string, cause error) error {
	return models.NewAppError("tools.file_read", cause).With("path", path)
}

func linkError(path string, cause error) error {
	return models.NewAppError("tools.link_bad", cause).With("path", path)
}

// IsTempName reports whether name has the form WriteFileAtomic and
// ReplaceSymlink use for temporary files: .<name>.tmp-<suffix>.
func IsTempName(name string) bool {
	i := pkgman.Strings_Index(name, ".tmp-")
	return len(name) > 0 && name[0] == '.' && i > 1 && i+len(".tmp-") < len(name)
}

// RemoveOldTemps deletes temporary files left in dir (not below it) by a
// write that was killed, once they are older than age. Folders are never
// removed. It returns the names it removed.
func RemoveOldTemps(dir string, age pkgman.Time_Duration) ([]string, error) {
	entries, err := pkgman.OS_ReadDir(dir)
	if err != nil {
		return nil, folderError(dir, err)
	}
	var removed []string
	cutoff := pkgman.Time_Now().Add(-age)
	for _, e := range entries {
		if e.IsDir() || !IsTempName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.ModTime().Before(cutoff) {
			continue
		}
		if !info.Mode().IsRegular() && info.Mode()&pkgman.IO_fs_ModeSymlink == 0 {
			continue
		}
		path := pkgman.Path_filepath_Join(dir, e.Name())
		if err := pkgman.OS_Remove(path); err != nil {
			return removed, writeError(path, err)
		}
		removed = append(removed, e.Name())
	}
	return removed, nil
}
