package errman

import (
	"fetchhost/pkgs"
)

const logFileMode pkgman.IO_fs_FileMode = 0o600

// rotatingFile is a log file that rotates by size (path.1, path.2, ...).
type rotatingFile struct {
	path string
	max  int64
	keep int
	f    *pkgman.OS_File
	size int64
}

func openRotating(path string, max int64, keep int) (*rotatingFile, error) {
	r := &rotatingFile{path: path, max: max, keep: keep}
	if err := r.open(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *rotatingFile) open() error {
	f, err := pkgman.OS_OpenFile(r.path, pkgman.OS_O_APPEND|pkgman.OS_O_CREATE|pkgman.OS_O_WRONLY, logFileMode)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.f, r.size = f, st.Size()
	return nil
}

func (r *rotatingFile) write(p []byte) error {
	if r.size > 0 && r.size+int64(len(p)) > r.max {
		if err := r.rotate(); err != nil {
			return err
		}
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return err
}

func (r *rotatingFile) rotate() error {
	r.f.Close()
	r.f = nil
	if r.keep == 0 {
		if err := pkgman.OS_Remove(r.path); err != nil && !pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
			return err
		}
		return r.open()
	}
	for i := r.keep - 1; i >= 1; i-- {
		err := pkgman.OS_Rename(r.backup(i), r.backup(i+1))
		if err != nil && !pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
			return err
		}
	}
	if err := pkgman.OS_Rename(r.path, r.backup(1)); err != nil && !pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		return err
	}
	return r.open()
}

func (r *rotatingFile) backup(i int) string {
	return r.path + "." + pkgman.Strconv_Itoa(i)
}

func (r *rotatingFile) close() {
	if r.f != nil {
		r.f.Close()
		r.f = nil
	}
}
