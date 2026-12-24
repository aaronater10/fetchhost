package boot

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
)

// makeDirs creates the user folder and its subfolders if missing.
// It reports whether the user folder itself was created.
func makeDirs(env *Env) (bool, *models.AppError) {
	created := !exists(env.UserDir)
	for _, dir := range []string{env.UserDir, env.KeysDir, env.CustomDir, env.StateDir, env.LogsDir} {
		err := pkgman.OS_Mkdir(dir, env.Modes.Dir)
		if err != nil && !pkgman.Errors_Is(err, pkgman.IO_fs_ErrExist) {
			return false, permError(dir, err)
		}
		st, err := pkgman.OS_Stat(dir)
		if err != nil {
			return false, permError(dir, err)
		}
		if !st.IsDir() {
			return false, permError(dir, pkgman.Errors_New("not a folder"))
		}
	}
	return created, nil
}

// sweepModes keeps the user folder private. Folders are set to the dir mode.
// Files only ever lose bits, up to the file mode. Links are skipped, and so
// are files in keys/: a loose key is refused when it is loaded, like ssh does,
// so the user learns it was exposed.
func sweepModes(env *Env) *models.AppError {
	root, err := pkgman.Path_filepath_EvalSymlinks(env.UserDir)
	if err != nil {
		return permError(env.UserDir, err)
	}
	keysDir := pkgman.Path_filepath_Join(root, env.Conf.General.Dirs.Keys)

	var bad *models.AppError
	walkErr := pkgman.Path_filepath_WalkDir(root, func(path string, d pkgman.IO_fs_DirEntry, err error) error {
		if err != nil {
			bad = permError(path, err)
			return err
		}
		if d.Type()&pkgman.IO_fs_ModeSymlink != 0 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			bad = permError(path, err)
			return err
		}
		perm := info.Mode().Perm()

		var want pkgman.IO_fs_FileMode
		switch {
		case d.IsDir():
			want = env.Modes.Dir
		case info.Mode().IsRegular():
			if pkgman.Path_filepath_Dir(path) == keysDir {
				return nil
			}
			want = perm & env.Modes.File
		default:
			return nil
		}

		if perm != want {
			if err := pkgman.OS_Chmod(path, want); err != nil {
				bad = permError(path, err)
				return err
			}
			errman.Debug(pkgman.Fmt_Sprintf("mode of %s set to %04o (was %04o)", path, want, perm))
		}
		return nil
	})
	if bad != nil {
		return bad
	}
	if walkErr != nil {
		return permError(root, walkErr)
	}
	return nil
}

func permError(path string, cause error) *models.AppError {
	return models.NewAppError("boot.permissions", cause).With("path", path)
}
