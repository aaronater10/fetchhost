package installman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// defaultFolder is where install puts the app when no folder is typed.
const defaultFolder = "fh_client"

// The fh link in the install root and what it points at.
const (
	linkName   = "fh"
	linkTarget = appDirName + "/" + currentName + "/" + binaryName
)

// Setup is the first install: it copies the running program into a new
// install folder. It needs no network.
type Setup struct {
	Exe       string // the running program, with links resolved
	Version   string
	Installed bool // the running program is an installed copy already
}

// Folder turns what the user typed into the full path of the install folder
// and checks it can be used. It changes nothing.
func (s *Setup) Folder(typed string) (string, *models.AppError) {
	if s.Installed {
		return "", models.NewAppError("installman.already_installed", nil).With("path", s.Exe)
	}
	if !validVersion(s.Version) {
		return "", models.NewAppError("installman.bad_version", nil).With("version", s.Version)
	}
	if pkgman.Strings_TrimSpace(typed) == "" {
		typed = defaultFolder
	}
	folder, err := pkgman.Path_filepath_Abs(typed)
	if err != nil {
		return "", models.NewAppError("tools.folder_bad", err).With("path", typed)
	}
	if err := emptyOrMissing(folder); err != nil {
		return "", err
	}
	return folder, nil
}

// emptyOrMissing refuses a path that holds anything.
func emptyOrMissing(folder string) *models.AppError {
	if _, err := pkgman.OS_Lstat(folder); pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		return nil
	}
	info, err := pkgman.OS_Stat(folder)
	if err != nil {
		return models.NewAppError("tools.folder_bad", err).With("path", folder)
	}
	if !info.IsDir() {
		return models.NewAppError("installman.setup_folder_used", nil).With("path", folder)
	}
	entries, err := pkgman.OS_ReadDir(folder)
	if err != nil {
		return models.NewAppError("tools.folder_bad", err).With("path", folder)
	}
	if len(entries) > 0 {
		return models.NewAppError("installman.setup_folder_used", nil).With("path", folder)
	}
	return nil
}

// Install builds the install folder: app/<version> with the program and its
// license, the app/current and fh links, and tmp. The links are relative, so
// the folder can move. On a failure only what it made is removed.
func (s *Setup) Install(ctx pkgman.Context_Context, folder string) *models.AppError {
	folder, err := s.Folder(folder) // again: it may have changed while the user was asked
	if err != nil {
		return err
	}
	var made madePaths
	if err := s.build(ctx, folder, &made); err != nil {
		made.remove()
		return err
	}
	return nil
}

func (s *Setup) build(ctx pkgman.Context_Context, folder string, made *madePaths) *models.AppError {
	failed := func(err error) *models.AppError {
		return models.NewAppError("installman.setup_failed", err).With("path", folder)
	}
	appDir := pkgman.Path_filepath_Join(folder, appDirName)
	versionDir := pkgman.Path_filepath_Join(appDir, s.Version)
	binary := pkgman.Path_filepath_Join(versionDir, binaryName)

	if err := made.dirs(folder); err != nil {
		return failed(err)
	}
	for _, dir := range []string{appDir, versionDir, pkgman.Path_filepath_Join(folder, tmpDirName)} {
		if err := made.dir(dir); err != nil {
			return failed(err)
		}
	}
	if err := made.copy(s.Exe, binary, exeMode); err != nil {
		return failed(err)
	}
	license := pkgman.Path_filepath_Join(pkgman.Path_filepath_Dir(s.Exe), licenseName)
	if info, err := pkgman.OS_Lstat(license); err == nil && info.Mode().IsRegular() {
		if err := made.copy(license, pkgman.Path_filepath_Join(versionDir, licenseName), fileMode); err != nil {
			return failed(err)
		}
	}
	if err := smokeTest(ctx, binary, s.Version); err != nil {
		return models.NewAppError("installman.setup_failed", pkgman.Errors_New(err.Args["reason"])).With("path", folder)
	}
	if err := made.link(pkgman.Path_filepath_Join(appDir, currentName), s.Version); err != nil {
		return failed(err)
	}
	if err := made.link(pkgman.Path_filepath_Join(folder, linkName), linkTarget); err != nil {
		return failed(err)
	}
	if ctx.Err() != nil {
		return failed(ctx.Err())
	}
	return nil
}

// madePaths are the files and folders an install made, in order. Each one is
// made new: something that is already there is an error, never replaced.
type madePaths []string

// dirs makes path and its missing parents.
func (m *madePaths) dirs(path string) error {
	var missing []string
	for p := path; ; p = pkgman.Path_filepath_Dir(p) {
		_, err := pkgman.OS_Stat(p)
		if err == nil {
			break
		}
		if !pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
			return err
		}
		missing = append(missing, p)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := m.dir(missing[i]); err != nil {
			return err
		}
	}
	return nil
}

func (m *madePaths) dir(path string) error {
	if err := pkgman.OS_Mkdir(path, dirMode); err != nil {
		return err
	}
	*m = append(*m, path)
	return nil
}

func (m *madePaths) link(path, target string) error {
	if err := pkgman.OS_Symlink(target, path); err != nil {
		return err
	}
	*m = append(*m, path)
	return nil
}

func (m *madePaths) copy(from, to string, mode pkgman.IO_fs_FileMode) error {
	in, err := pkgman.OS_Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := pkgman.OS_OpenFile(to, pkgman.OS_O_WRONLY|pkgman.OS_O_CREATE|pkgman.OS_O_EXCL, mode)
	if err != nil {
		return err
	}
	*m = append(*m, to)
	_, err = pkgman.IO_Copy(out, in)
	if err == nil {
		err = out.Chmod(mode) // not changed by the umask
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// remove deletes what was made, last first. A folder that got something else
// in it meanwhile is not empty, so it stays.
func (m *madePaths) remove() {
	for i := len(*m) - 1; i >= 0; i-- {
		pkgman.OS_Remove((*m)[i])
	}
}
