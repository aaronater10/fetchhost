package signkit

import (
	"testing"

	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

func newKey(t *testing.T) (pub string, priv pkgman.Crypto_ed25519_PrivateKey) {
	t.Helper()
	p, k, err := pkgman.Crypto_ed25519_GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return Encode(p), k
}

func TestParseKey(t *testing.T) {
	_, priv := newKey(t)
	text := EncodeSeed(priv)
	got, err := ParseKey(" " + text + "\n")
	if err != nil || !got.Equal(priv) {
		t.Fatalf("round trip: %v", err)
	}
	for _, bad := range []string{"", "c2hvcnQ=", text + "!", text[:20]} {
		if _, err := ParseKey(bad); err == nil {
			t.Errorf("%d characters accepted", len(bad))
		} else if bad != "" && pkgman.Strings_Contains(err.Error(), bad) {
			t.Error("the error shows the key")
		}
	}
	const name = "FH_TEST_SIGNING_KEY"
	t.Setenv(name, "")
	if _, err := KeyFromEnv(name); err == nil || !pkgman.Strings_Contains(err.Error(), name) {
		t.Errorf("not set: %v", err)
	}
	t.Setenv(name, text)
	if k, err := KeyFromEnv(name); err != nil || !k.Equal(priv) {
		t.Errorf("set: %v", err)
	}
}

func TestSign(t *testing.T) {
	pub, priv := newKey(t)
	other, _ := newKey(t)
	data := []byte("data")
	sig, err := Sign(priv, data, []string{other, pub})
	if err != nil {
		t.Fatal(err)
	}
	if err := tools.VerifyDetached([]string{pub}, data, sig); err != nil {
		t.Error(err)
	}
	if _, err := Sign(priv, data, []string{other}); err == nil {
		t.Error("signed with a key the app does not trust")
	}
}

func TestCheckKeys(t *testing.T) {
	pub, _ := newKey(t)
	if err := CheckKeys("list", []string{pub}); err != nil {
		t.Error(err)
	}
	bad := [][]string{nil, {"nope"}, {pub, "c2hvcnQ="}}
	for k := range testKeys {
		bad = append(bad, []string{pub, k})
	}
	for _, keys := range bad {
		if CheckKeys("list", keys) == nil {
			t.Errorf("%v accepted", keys)
		}
	}
}

func TestText(t *testing.T) {
	if got := Text(pkgman.Errors_New("plain")); got != "plain" {
		t.Error(got)
	}
	e := models.NewAppError("dbman.file_missing", pkgman.Errors_New("why")).With("file", "x.fhdb")
	if got := Text(e); !pkgman.Strings_Contains(got, "x.fhdb") || !pkgman.Strings_HasSuffix(got, "(why)") {
		t.Error(got)
	}
}
