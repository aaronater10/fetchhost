package models

import (
	"fetchhost/pkgs"
)

const dbVersionSuffix = "_db_version"

// DBHeader is the header of a .fhdb file.
type DBHeader struct {
	Schema         int    // "db_schema"
	MinAppVersion  string // "min_app_version"
	ContentVersion string // "<name>_db_version"
}

// SchemaRange is the DB schema range the app supports.
type SchemaRange struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// DBManifest is the signed list of DB file hashes.
type DBManifest struct {
	ManifestVersion int               `json:"manifest_version"`
	DBVersion       string            `json:"db_version"`
	Files           map[string]string `json:"files"` // file name -> SHA-256 hex
}

// ParseDBHeader reads and checks the header of a .fhdb file.
func ParseDBHeader(data []byte) (DBHeader, *AppError) {
	var h DBHeader
	var top map[string]pkgman.JSON_RawMessage
	if err := pkgman.JSON_Unmarshal(data, &top); err != nil {
		return h, NewAppError("dbman.invalid_field", err)
	}

	raw, ok := top["db_schema"]
	if !ok {
		return h, headerError("missing db_schema")
	}
	if err := pkgman.JSON_Unmarshal(raw, &h.Schema); err != nil || h.Schema < 1 {
		return h, headerError("db_schema must be a whole number of 1 or more")
	}

	raw, ok = top["min_app_version"]
	if !ok {
		return h, headerError("missing min_app_version")
	}
	if err := pkgman.JSON_Unmarshal(raw, &h.MinAppVersion); err != nil || !validVersion(h.MinAppVersion) {
		return h, headerError("min_app_version must be a version such as 0.1.0")
	}

	key := ""
	for k := range top {
		if pkgman.Strings_HasSuffix(k, dbVersionSuffix) && k != dbVersionSuffix {
			if key != "" {
				return h, headerError("more than one *" + dbVersionSuffix + " key")
			}
			key = k
		}
	}
	if key == "" {
		return h, headerError("missing *" + dbVersionSuffix)
	}
	if err := pkgman.JSON_Unmarshal(top[key], &h.ContentVersion); err != nil || !validVersion(h.ContentVersion) {
		return h, headerError(key + " must be a version such as 0.1.0")
	}
	return h, nil
}

// CheckCompat reports whether the app can use a DB.
// tooNew means the DB needs a newer app; tooOld means the DB is too old.
// A dev build skips the version check. A bad app version counts as tooNew.
// A pre-release counts as the version it leads up to, so 0.2.0-dev.1 can use
// a DB that needs 0.2.0.
func CheckCompat(h DBHeader, appVersion string, r SchemaRange) (ok, tooNew, tooOld bool, neededAppVersion string) {
	if h.Schema > r.Max {
		return false, true, false, h.MinAppVersion
	}
	if h.Schema < r.Min {
		return false, false, true, ""
	}
	if appVersion == DevAppVersion {
		return true, false, false, ""
	}
	if !validVersion(appVersion) || pkgman.Semver_Compare(semverOf(h.MinAppVersion), releaseOf(semverOf(appVersion), h.MinAppVersion)) > 0 {
		return false, true, false, h.MinAppVersion
	}
	return true, false, false, ""
}

// releaseOf drops the pre-release part of version v. It keeps it when the DB
// itself asks for a pre-release, so the two are compared in full.
func releaseOf(v, minApp string) string {
	if pkgman.Semver_Prerelease(semverOf(minApp)) != "" {
		return v
	}
	base, _, _ := pkgman.Strings_Cut(pkgman.Semver_Canonical(v), "-")
	return base
}

// semverOf adds the "v" prefix semver needs.
func semverOf(v string) string {
	if pkgman.Strings_HasPrefix(v, "v") {
		return v
	}
	return "v" + v
}

func validVersion(v string) bool {
	return v != "" && pkgman.Semver_IsValid(semverOf(v))
}

func headerError(detail string) *AppError {
	return NewAppError("dbman.invalid_field", pkgman.Errors_New(detail))
}
