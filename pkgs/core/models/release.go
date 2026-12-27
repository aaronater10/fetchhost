package models

import (
	"fetchhost/pkgs"
)

// Files every app release carries next to its archives.
const (
	AppSumsFile     = "SHA256SUMS"     // SHA-256 of every other file
	AppSumsSigFile  = "SHA256SUMS.sig" // base64 ed25519 signature over SHA256SUMS
	AppBreakingFile = "breaking.json"  // whether moving to this version breaks something
)

// AppArchiveName is the archive for one version and platform.
func AppArchiveName(version, goos, goarch string) string {
	return "fetchhost_" + version + "_" + goos + "_" + goarch + ".tar.gz"
}

// AppRelease is one published app release.
type AppRelease struct {
	Version    string // without the leading v, e.g. 0.2.0
	Tag        string // e.g. v0.2.0
	Prerelease bool
	Assets     map[string]ReleaseAsset // by file name
}

// ReleaseAsset is one file of a release.
type ReleaseAsset struct {
	Name string
	Size int64 // as the source reports it; 0 when unknown
	URL  string
}

// ReleaseSource lists app releases and downloads their files. The real one
// reads GitHub Releases; a development run may use a local folder instead.
type ReleaseSource interface {
	// Releases lists the published releases. Drafts are left out;
	// pre-releases are included and marked.
	Releases(ctx pkgman.Context_Context) ([]AppRelease, *AppError)
	// Download writes one file to w. More than max bytes is an error.
	Download(ctx pkgman.Context_Context, a ReleaseAsset, w pkgman.IO_Writer, max int64) *AppError
}

// BreakingInfo is the content of breaking.json.
type BreakingInfo struct {
	Breaking bool   `json:"breaking"`
	Note     string `json:"note"` // one short line saying what breaks
	Unknown  bool   `json:"-"`    // the information could not be read or checked
}

// ParseBreaking reads breaking.json strictly: both fields, nothing else, and
// a one-line note.
func ParseBreaking(data []byte) (BreakingInfo, *AppError) {
	var raw struct {
		Breaking *bool   `json:"breaking"`
		Note     *string `json:"note"`
	}
	dec := pkgman.JSON_NewDecoder(pkgman.Bytes_NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil || dec.More() {
		return BreakingInfo{}, releaseFileError(AppBreakingFile, "is not valid JSON with only breaking and note")
	}
	if raw.Breaking == nil || raw.Note == nil {
		return BreakingInfo{}, releaseFileError(AppBreakingFile, "needs both breaking and note")
	}
	note := pkgman.Strings_TrimSpace(*raw.Note)
	if pkgman.Strings_ContainsAny(note, "\r\n") || len(note) > 200 {
		return BreakingInfo{}, releaseFileError(AppBreakingFile, "note must be one short line")
	}
	return BreakingInfo{Breaking: *raw.Breaking, Note: note}, nil
}

// ParseSHA256Sums reads a SHA256SUMS file: lines of "<hex>  <name>" as
// sha256sum writes them. A name listed twice or a bad line is an error.
func ParseSHA256Sums(data []byte) (map[string]string, *AppError) {
	sums := map[string]string{}
	for n, line := range pkgman.Strings_Split(string(data), "\n") {
		line = pkgman.Strings_TrimSuffix(line, "\r")
		if pkgman.Strings_TrimSpace(line) == "" {
			continue
		}
		bad := releaseFileError(AppSumsFile, "line "+pkgman.Strconv_Itoa(n+1)+" is not \"<sha256>  <file>\"")
		if len(line) < 67 || (line[64:66] != "  " && line[64:66] != " *") {
			return nil, bad
		}
		hash, name := line[:64], line[66:]
		if _, err := pkgman.Encoding_hex_DecodeString(hash); err != nil || pkgman.Strings_ToLower(hash) != hash {
			return nil, bad
		}
		if name == "" || pkgman.Strings_ContainsAny(name, "/\\") {
			return nil, bad
		}
		if _, dup := sums[name]; dup {
			return nil, releaseFileError(AppSumsFile, name+" is listed twice")
		}
		sums[name] = hash
	}
	if len(sums) == 0 {
		return nil, releaseFileError(AppSumsFile, "lists no files")
	}
	return sums, nil
}

func releaseFileError(file, detail string) *AppError {
	return NewAppError("installman.release_file_bad", pkgman.Errors_New(detail)).With("file", file)
}
