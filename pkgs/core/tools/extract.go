package tools

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// ExtractRules say what an archive may hold.
type ExtractRules struct {
	Files    map[string]pkgman.IO_fs_FileMode // allowed top-level file -> mode it is written with
	MaxBytes int64                            // most bytes all files may hold together
}

// ExtractTarGz unpacks a .tar.gz into dir, which must exist and be empty.
// Only plain files named in rules.Files, at the top level, are accepted:
// absolute paths, "..", folders, links and special files are refused, as is
// anything over the size limit. Every rule file must be present. On an error
// dir may hold part of the files; the caller removes it.
func ExtractTarGz(archive, dir string, rules ExtractRules) *models.AppError {
	f, err := pkgman.OS_Open(archive)
	if err != nil {
		return models.NewAppError("tools.file_read", err).With("path", archive)
	}
	defer f.Close()
	gz, err := pkgman.Compress_gzip_NewReader(f)
	if err != nil {
		return archiveBad("it is not a gzip file")
	}
	defer gz.Close()

	tr := pkgman.Archive_tar_NewReader(gz)
	seen := map[string]bool{}
	var total int64
	for {
		h, err := tr.Next()
		if pkgman.Errors_Is(err, pkgman.IO_EOF) {
			break
		}
		if err != nil {
			return archiveBad("it is not a valid tar archive")
		}
		name := pkgman.Strings_TrimPrefix(h.Name, "./")
		if h.Typeflag == pkgman.Archive_tar_TypeDir && (name == "" || name == ".") {
			continue // the archive's own top folder entry
		}
		switch {
		case pkgman.Strings_HasPrefix(h.Name, "/"):
			return archiveBad("it has an absolute path: " + pkgman.Strconv_Quote(h.Name))
		case hasDotDot(name):
			return archiveBad("it has a path that leaves the folder: " + pkgman.Strconv_Quote(h.Name))
		case h.Typeflag != pkgman.Archive_tar_TypeReg && h.Typeflag != '\x00':
			return archiveBad("it has something that is not a plain file: " + pkgman.Strconv_Quote(h.Name))
		case pkgman.Strings_ContainsAny(name, "/\\"):
			return archiveBad("it has a file in a subfolder: " + pkgman.Strconv_Quote(h.Name))
		}
		mode, ok := rules.Files[name]
		if !ok {
			return archiveBad("it has an unexpected file: " + pkgman.Strconv_Quote(name))
		}
		if seen[name] {
			return archiveBad(pkgman.Strconv_Quote(name) + " is in it twice")
		}
		seen[name] = true
		if h.Size < 0 || total+h.Size > rules.MaxBytes {
			return archiveBad("its files are larger than the limit")
		}
		total += h.Size
		if err := writeFrom(pkgman.Path_filepath_Join(dir, name), tr, h.Size, mode); err != nil {
			return err
		}
	}
	for name := range rules.Files {
		if !seen[name] {
			return archiveBad(pkgman.Strconv_Quote(name) + " is missing")
		}
	}
	return nil
}

// writeFrom writes exactly size bytes from r into a new file with mode.
func writeFrom(path string, r pkgman.IO_Reader, size int64, mode pkgman.IO_fs_FileMode) *models.AppError {
	out, err := pkgman.OS_OpenFile(path, pkgman.OS_O_WRONLY|pkgman.OS_O_CREATE|pkgman.OS_O_EXCL, mode)
	if err != nil {
		return models.NewAppError("tools.file_write", err).With("path", path)
	}
	n, err := pkgman.IO_Copy(out, pkgman.IO_LimitReader(r, size))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return models.NewAppError("tools.file_write", err).With("path", path)
	}
	if n != size {
		return archiveBad("it ends early")
	}
	// The umask may have taken bits away; set the exact mode.
	if err := pkgman.OS_Chmod(path, mode); err != nil {
		return models.NewAppError("tools.file_write", err).With("path", path)
	}
	return nil
}

func hasDotDot(name string) bool {
	for _, part := range pkgman.Strings_Split(pkgman.Strings_ReplaceAll(name, "\\", "/"), "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func archiveBad(reason string) *models.AppError {
	return models.NewAppError("tools.archive_bad", nil).With("reason", reason)
}
