package errman

import (
	"testing"

	"fetchhost/pkgs"
)

func TestInfoToFile(t *testing.T) {
	var out, errOut pkgman.Bytes_Buffer
	l := New(&out, &errOut)
	l.InfoToFile("no file yet")
	path := pkgman.Path_filepath_Join(t.TempDir(), "fh.log")
	if err := l.AttachFile(path, 1, 1); err != nil {
		t.Fatal(err)
	}
	l.InfoToFile("only in the file")
	l.Close()
	data, _ := pkgman.OS_ReadFile(path)
	if !pkgman.Strings_HasSuffix(string(data), " [fetchhost: INFO] only in the file\n") || pkgman.Strings_Contains(string(data), "no file yet") {
		t.Errorf("file holds %q", data)
	}
	if out.Len()+errOut.Len() != 0 {
		t.Errorf("printed %q %q", out.String(), errOut.String())
	}
}
