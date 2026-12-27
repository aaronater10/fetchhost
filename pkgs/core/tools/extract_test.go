package tools_test

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/tools"
)

// entry is one item put into a test archive.
type entry struct {
	name     string
	data     string
	typeflag byte
	link     string
	mode     int64
}

func file(name, data string) entry {
	return entry{name: name, data: data, typeflag: pkgman.Archive_tar_TypeReg, mode: 0o600}
}

// makeArchive writes a .tar.gz with the entries and returns its path.
func makeArchive(t *testing.T, entries ...entry) string {
	t.Helper()
	var buf pkgman.Bytes_Buffer
	gz := pkgman.Compress_gzip_NewWriter(&buf)
	tw := pkgman.Archive_tar_NewWriter(gz)
	for _, e := range entries {
		h := &pkgman.Archive_tar_Header{Name: e.name, Typeflag: e.typeflag, Linkname: e.link, Mode: e.mode}
		if e.typeflag == pkgman.Archive_tar_TypeReg {
			h.Size = int64(len(e.data))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.typeflag == pkgman.Archive_tar_TypeReg {
			if _, err := tw.Write([]byte(e.data)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	path := pkgman.Path_filepath_Join(t.TempDir(), "test.tar.gz")
	if err := pkgman.OS_WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

var appRules = tools.ExtractRules{
	Files:    map[string]pkgman.IO_fs_FileMode{"fetchhost": 0o755, "LICENSE": 0o644},
	MaxBytes: 100,
}

func TestExtractGood(t *testing.T) {
	archive := makeArchive(t,
		entry{name: "./", typeflag: pkgman.Archive_tar_TypeDir, mode: 0o755},
		file("./fetchhost", "binary"),
		file("LICENSE", "license text"),
	)
	dir := t.TempDir()
	if err := tools.ExtractTarGz(archive, dir, appRules); err != nil {
		t.Fatalf("want ok, got %v", err)
	}
	for name, mode := range appRules.Files {
		path := pkgman.Path_filepath_Join(dir, name)
		if got := perm(t, path); got != mode {
			t.Errorf("%s mode = %o, want %o", name, got, mode)
		}
	}
	if got := readFile(t, pkgman.Path_filepath_Join(dir, "fetchhost")); got != "binary" {
		t.Errorf("fetchhost = %q", got)
	}
	if got := readFile(t, pkgman.Path_filepath_Join(dir, "LICENSE")); got != "license text" {
		t.Errorf("LICENSE = %q", got)
	}
	entries, _ := pkgman.OS_ReadDir(dir)
	if len(entries) != 2 {
		t.Errorf("want 2 files, got %d", len(entries))
	}
}

func TestExtractRefused(t *testing.T) {
	lic := file("LICENSE", "x")
	cases := []struct {
		name    string
		entries []entry
		reason  string // part of the reason
	}{
		{"absolute path", []entry{file("/etc/fetchhost", "x"), lic}, "absolute"},
		{"dot-dot", []entry{file("../fetchhost", "x"), lic}, "leaves the folder"},
		{"dot-dot inside", []entry{file("a/../../fetchhost", "x"), lic}, "leaves the folder"},
		{"nested path", []entry{file("bin/fetchhost", "x"), lic}, "subfolder"},
		{"folder", []entry{{name: "bin/", typeflag: pkgman.Archive_tar_TypeDir, mode: 0o755}, lic}, "not a plain file"},
		{"symlink", []entry{{name: "fetchhost", typeflag: pkgman.Archive_tar_TypeSymlink, link: "/bin/sh"}, lic}, "not a plain file"},
		{"hardlink", []entry{{name: "fetchhost", typeflag: pkgman.Archive_tar_TypeLink, link: "LICENSE"}, lic}, "not a plain file"},
		{"device", []entry{{name: "fetchhost", typeflag: pkgman.Archive_tar_TypeChar}, lic}, "not a plain file"},
		{"fifo", []entry{{name: "fetchhost", typeflag: pkgman.Archive_tar_TypeFifo}, lic}, "not a plain file"},
		{"file not in rules", []entry{file("fetchhost", "x"), lic, file("extra", "x")}, "unexpected"},
		{"file twice", []entry{file("fetchhost", "x"), file("fetchhost", "y"), lic}, "twice"},
		{"missing rule file", []entry{file("fetchhost", "x")}, "missing"},
		{"one file over MaxBytes", []entry{file("fetchhost", string(make([]byte, 101))), lic}, "larger"},
		{"total over MaxBytes", []entry{file("fetchhost", string(make([]byte, 60))), file("LICENSE", string(make([]byte, 60)))}, "larger"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := tools.ExtractTarGz(makeArchive(t, c.entries...), t.TempDir(), appRules)
			e := wantID(t, err, "tools.archive_bad")
			if !pkgman.Strings_Contains(e.Args["reason"], c.reason) {
				t.Errorf("reason %q does not say %q", e.Args["reason"], c.reason)
			}
		})
	}
}

func TestExtractBadFiles(t *testing.T) {
	plain := pkgman.Path_filepath_Join(t.TempDir(), "plain.tar.gz")
	writeFile(t, plain, "this is not gzip", 0o600)
	e := wantID(t, tools.ExtractTarGz(plain, t.TempDir(), appRules), "tools.archive_bad")
	if !pkgman.Strings_Contains(e.Args["reason"], "gzip") {
		t.Errorf("reason %q does not say gzip", e.Args["reason"])
	}

	missing := pkgman.Path_filepath_Join(t.TempDir(), "missing.tar.gz")
	wantID(t, tools.ExtractTarGz(missing, t.TempDir(), appRules), "tools.file_read")
}
