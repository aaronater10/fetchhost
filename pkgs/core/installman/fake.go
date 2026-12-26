package installman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// LocalReleases reads releases from a folder, one subfolder per tag
// (v0.2.0/), each holding that release's files. It is for development runs
// only; its files still need the app signing key.
type LocalReleases struct {
	Dir string
}

// Releases lists the tag folders. A version with a pre-release part is
// marked as a pre-release.
func (l LocalReleases) Releases(ctx pkgman.Context_Context) ([]models.AppRelease, *models.AppError) {
	entries, err := pkgman.OS_ReadDir(l.Dir)
	if err != nil {
		return nil, models.NewAppError("tools.file_read", err).With("path", l.Dir)
	}
	var out []models.AppRelease
	for _, e := range entries {
		v := pkgman.Strings_TrimPrefix(e.Name(), "v")
		if !e.IsDir() || !pkgman.Strings_HasPrefix(e.Name(), "v") || !validVersion(v) {
			continue
		}
		rel := models.AppRelease{Version: v, Tag: e.Name(), Prerelease: !isStable(v), Assets: map[string]models.ReleaseAsset{}}
		files, ferr := pkgman.OS_ReadDir(pkgman.Path_filepath_Join(l.Dir, e.Name()))
		if ferr != nil {
			continue
		}
		for _, f := range files {
			if f.Type().IsRegular() {
				rel.Assets[f.Name()] = models.ReleaseAsset{Name: f.Name(), URL: pkgman.Path_filepath_Join(l.Dir, e.Name(), f.Name())}
			}
		}
		out = append(out, rel)
	}
	return out, nil
}

// Download copies one file, refusing more than max bytes.
func (l LocalReleases) Download(ctx pkgman.Context_Context, a models.ReleaseAsset, w pkgman.IO_Writer, max int64) *models.AppError {
	f, err := pkgman.OS_Open(a.URL)
	if err != nil {
		return models.NewAppError("tools.file_read", err).With("path", a.URL)
	}
	defer f.Close()
	n, err := pkgman.IO_Copy(w, pkgman.IO_LimitReader(f, max+1))
	if err != nil {
		return models.NewAppError("tools.file_read", err).With("path", a.URL)
	}
	if n > max {
		return tooLarge(a.Name, max)
	}
	return nil
}
