package installman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestLocalReleases(t *testing.T) {
	dir := t.TempDir()
	mk := func(parts ...string) string {
		p := pkgman.Path_filepath_Join(append([]string{dir}, parts...)...)
		pkgman.OS_MkdirAll(p, 0o755)
		return p
	}
	write := func(path, data string) { pkgman.OS_WriteFile(path, []byte(data), 0o644) }
	write(pkgman.Path_filepath_Join(mk("v0.2.0"), "a.txt"), "0123456789")
	mk("v0.2.0", "sub") // folders inside a release are not files
	mk("v0.3.0-dev.1")
	for _, skip := range []string{"latest", "0.4.0", "v1.2", "vjunk", "v0.5.0+build"} {
		mk(skip)
	}
	write(pkgman.Path_filepath_Join(dir, "v0.9.0"), "a file, not a release")

	src := LocalReleases{Dir: dir}
	list, err := src.Releases(ctx())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %+v", list)
	}
	byVersion := map[string]models.AppRelease{}
	for _, r := range list {
		byVersion[r.Version] = r
	}
	r := byVersion["0.2.0"]
	if r.Tag != "v0.2.0" || r.Prerelease || len(r.Assets) != 1 || r.Assets["a.txt"].Name != "a.txt" {
		t.Errorf("0.2.0: %+v", r)
	}
	if dev := byVersion["0.3.0-dev.1"]; !dev.Prerelease || len(dev.Assets) != 0 {
		t.Errorf("0.3.0-dev.1: %+v", dev)
	}

	a := r.Assets["a.txt"]
	var buf pkgman.Bytes_Buffer
	if err := src.Download(ctx(), a, &buf, 10); err != nil || buf.String() != "0123456789" {
		t.Errorf("download at the limit: %q %v", buf.String(), err)
	}
	e := src.Download(ctx(), a, &pkgman.Bytes_Buffer{}, 9)
	wantID(t, e, "installman.too_large")
	if e.Args["file"] != "a.txt" {
		t.Errorf("too_large names %q", e.Args["file"])
	}
	wantID(t, src.Download(ctx(), models.ReleaseAsset{Name: "x", URL: pkgman.Path_filepath_Join(dir, "missing")}, &buf, 10), "tools.file_read")

	_, err = LocalReleases{Dir: pkgman.Path_filepath_Join(dir, "missing")}.Releases(ctx())
	wantID(t, err, "tools.file_read")
}
