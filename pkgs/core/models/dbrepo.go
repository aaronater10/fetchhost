package models

import (
	"fetchhost/pkgs"
)

// DBRepo is the DB folder as a git clone of the official DB repo. Revisions
// are full commit hashes. Nothing here changes the working folder except
// Ensure and Checkout.
type DBRepo interface {
	Ensure(ctx pkgman.Context_Context) (cloned bool, err *AppError) // clone if the folder is missing
	Fetch(ctx pkgman.Context_Context) *AppError                     // new commits and tags
	Tags() ([]DBTag, *AppError)                                     // vX.Y.Z tags, newest first
	Head() (DBRev, *AppError)
	ResolveRevision(spec string) (DBRev, *AppError) // a tag, a full hash or a hash prefix
	TagsAt(hash string) ([]string, *AppError)
	NewestRelease() (DBRev, *AppError)            // on the mainline
	ReleaseBefore(hash string) (DBRev, *AppError) // the release a commit comes after
	FilesAt(hash string, names []string) (map[string][]byte, *AppError)
	HeaderAt(hash, name string) (DBHeader, *AppError)
	ManifestAt(hash string) (manifest, sig []byte, err *AppError)
	Checkout(hash string, onMainline bool) *AppError // hard: tracked files match git exactly
	Status() (DBRepoStatus, *AppError)
}

// DBRev is one commit of the DB repo.
type DBRev struct {
	Hash  string
	Short string
	Tags  []string // vX.Y.Z tags on this commit
}

// DBTag is a release tag and the commit it names.
type DBTag struct {
	Name string
	Hash string
}

// DBRepoStatus is where the DB folder stands.
type DBRepoStatus struct {
	Head       DBRev
	Newest     DBRev    // newest release; empty when there is none
	OnMainline bool     // HEAD is the mainline branch, not detached
	Behind     int      // newer releases after HEAD; -1 when HEAD is not on the mainline
	Edited     []string // managed files changed or removed on disk
	Fresh      bool     // cloned but never checked out
}

// DB integrity file names, in the DB repo and in the local record.
const (
	DBManifestFile    = "db.manifest"
	DBManifestSigFile = "db.manifest.sig"
)

// ParseDBManifest reads a manifest and checks that it lists exactly the
// managed files, each with a SHA-256 in lowercase hex.
func ParseDBManifest(data []byte, managed []string) (DBManifest, *AppError) {
	var m DBManifest
	dec := pkgman.JSON_NewDecoder(pkgman.Bytes_NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, NewAppError("gitman.manifest_bad", err)
	}
	if m.ManifestVersion != 1 {
		return m, NewAppError("gitman.manifest_bad", pkgman.Errors_New("manifest_version must be 1"))
	}
	if len(m.Files) != len(managed) {
		return m, NewAppError("gitman.manifest_bad", pkgman.Errors_New("it must list exactly the managed files"))
	}
	for _, name := range managed {
		sum, ok := m.Files[name]
		if !ok {
			return m, NewAppError("gitman.manifest_bad", pkgman.Errors_New(name+" is not listed"))
		}
		if !isSHA256Hex(sum) {
			return m, NewAppError("gitman.manifest_bad", pkgman.Errors_New(name+" has no valid SHA-256"))
		}
	}
	return m, nil
}

func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
