package models_test

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

const (
	hashA = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	hashB = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
)

func wantFileBad(t *testing.T, err *models.AppError, file string) {
	t.Helper()
	if err == nil || err.ID != "installman.release_file_bad" || err.Args["file"] != file {
		t.Fatalf("want installman.release_file_bad for %s, got %v", file, err)
	}
}

func TestParseSHA256Sums(t *testing.T) {
	data := hashA + "  fetchhost_0.2.0_linux_amd64.tar.gz\r\n\n" + hashB + " *breaking.json\n  \n"
	sums, err := models.ParseSHA256Sums([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(sums) != 2 || sums["fetchhost_0.2.0_linux_amd64.tar.gz"] != hashA || sums["breaking.json"] != hashB {
		t.Errorf("got %v", sums)
	}

	bad := map[string]string{
		"empty":           "",
		"only blank":      "\n  \n\r\n",
		"listed twice":    hashA + "  a.tar.gz\n" + hashB + "  a.tar.gz\n",
		"short hash":      hashA[:63] + "  a.tar.gz\n",
		"long hash":       hashA + "0  a.tar.gz\n",
		"not hex":         "z" + hashA[1:] + "  a.tar.gz\n",
		"upper case":      pkgman.Strings_ToUpper(hashA) + "  a.tar.gz\n",
		"one space":       hashA + " a.tar.gz\n",
		"tab":             hashA + "\ta.tar.gz\n",
		"no name":         hashA + "  \n",
		"name in folder":  hashA + "  bin/a.tar.gz\n",
		"backslash name":  hashA + `  bin\a.tar.gz` + "\n",
		"name first":      "a.tar.gz  " + hashA + "\n",
		"good then bad":   hashA + "  a.tar.gz\nnot a line\n",
		"hash alone":      hashA + "\n",
		"separator alone": hashA + "  ",
	}
	for name, in := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := models.ParseSHA256Sums([]byte(in))
			wantFileBad(t, err, models.AppSumsFile)
		})
	}
}

func TestParseBreaking(t *testing.T) {
	good := map[string]models.BreakingInfo{
		`{"breaking": false, "note": ""}`:                        {},
		`{"breaking": true, "note": "  the DB format changed "}`: {Breaking: true, Note: "the DB format changed"},
		`{"note": "x", "breaking": true}` + "\n":                 {Breaking: true, Note: "x"},
	}
	for in, want := range good {
		got, err := models.ParseBreaking([]byte(in))
		if err != nil || got != want {
			t.Errorf("%s: got %+v %v, want %+v", in, got, err, want)
		}
	}

	bad := map[string]string{
		"not JSON":        `breaking: true`,
		"empty":           ``,
		"missing note":    `{"breaking": true}`,
		"missing flag":    `{"note": "x"}`,
		"flag as text":    `{"breaking": "yes", "note": "x"}`,
		"note as number":  `{"breaking": true, "note": 5}`,
		"null note":       `{"breaking": true, "note": null}`,
		"two lines":       `{"breaking": true, "note": "one\ntwo"}`,
		"carriage return": `{"breaking": true, "note": "one\rtwo"}`,
		"too long":        `{"breaking": true, "note": "` + pkgman.Strings_Repeat("x", 201) + `"}`,
		"unknown field":   `{"breaking": true, "note": "x", "extra": 1}`,
		"two objects":     `{"breaking": true, "note": "x"} {"breaking": false, "note": ""}`,
		"a list":          `[{"breaking": true, "note": "x"}]`,
	}
	for name, in := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := models.ParseBreaking([]byte(in))
			wantFileBad(t, err, models.AppBreakingFile)
		})
	}

	// 200 characters is still one short line.
	if _, err := models.ParseBreaking([]byte(`{"breaking": true, "note": "` + pkgman.Strings_Repeat("x", 200) + `"}`)); err != nil {
		t.Errorf("200 characters refused: %v", err)
	}
}

func TestAppArchiveName(t *testing.T) {
	cases := map[[2]string]string{
		{"linux", "amd64"}:  "fetchhost_0.2.0_linux_amd64.tar.gz",
		{"linux", "arm64"}:  "fetchhost_0.2.0_linux_arm64.tar.gz",
		{"darwin", "amd64"}: "fetchhost_0.2.0_darwin_amd64.tar.gz",
		{"darwin", "arm64"}: "fetchhost_0.2.0_darwin_arm64.tar.gz",
	}
	for p, want := range cases {
		if got := models.AppArchiveName("0.2.0", p[0], p[1]); got != want {
			t.Errorf("%v: %s, want %s", p, got, want)
		}
	}
	if got := models.AppArchiveName("0.1.0-dev.3", "linux", "amd64"); got != "fetchhost_0.1.0-dev.3_linux_amd64.tar.gz" {
		t.Errorf("dev build: %s", got)
	}
}
