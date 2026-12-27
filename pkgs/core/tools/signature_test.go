package tools_test

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/tools"
)

func TestVerifyDetached(t *testing.T) {
	data := []byte("manifest contents\n")
	pub, priv := newKey(t)
	other, otherPriv := newKey(t)
	good := sign(priv, data)
	b64 := pkgman.Encoding_base64_StdEncoding.EncodeToString

	ok := []struct {
		name string
		keys []string
		sig  []byte
	}{
		{"one key", []string{pub}, good},
		{"trailing newline", []string{pub}, append(append([]byte{}, good...), '\n')},
		{"spaces around", []string{pub}, []byte("  " + string(good) + " \n")},
		{"second of two keys", []string{other, pub}, good},
		{"bad keys skipped", []string{"not base64!", b64([]byte("short")), "", pub}, good},
	}
	for _, c := range ok {
		t.Run(c.name, func(t *testing.T) {
			if err := tools.VerifyDetached(c.keys, data, c.sig); err != nil {
				t.Fatalf("want ok, got %v", err)
			}
		})
	}

	bad := []struct {
		name string
		keys []string
		data []byte
		sig  []byte
	}{
		{"wrong key", []string{other}, data, good},
		{"signed by another key", []string{pub}, data, sign(otherPriv, data)},
		{"bad base64", []string{pub}, data, []byte("%%% not base64 %%%")},
		{"wrong length", []string{pub}, data, []byte(b64(make([]byte, 32)))},
		{"empty signature", []string{pub}, data, nil},
		{"empty key list", nil, data, good},
		{"only bad keys", []string{"not base64!", b64([]byte("short"))}, data, good},
		{"changed data", []string{pub}, []byte("manifest contents!\n"), good},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			wantID(t, tools.VerifyDetached(c.keys, c.data, c.sig), "tools.signature_bad")
		})
	}
}

func TestSHA256Hex(t *testing.T) {
	cases := map[string]string{
		"":    "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"abc": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	}
	for in, want := range cases {
		if got := tools.SHA256Hex([]byte(in)); got != want {
			t.Errorf("SHA256Hex(%q) = %s, want %s", in, got, want)
		}
	}
}
