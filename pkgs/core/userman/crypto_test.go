package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
)

func TestSealOpen(t *testing.T) {
	key, _ := GenerateKey()
	blob, err := Seal(key, "alice", FieldPassword, secret(alicePass))
	if err != nil {
		t.Fatal(err)
	}
	noSecrets(t, "the sealed blob", blob)
	again, _ := Seal(key, "alice", FieldPassword, secret(alicePass))
	if again == blob {
		t.Error("two seals of the same secret are the same")
	}
	got, err := Open(key, "alice", FieldPassword, blob)
	if err != nil || string(got.Bytes()) != alicePass {
		t.Fatalf("Open = %v", err)
	}

	// An empty secret seals and opens too.
	empty, _ := Seal(key, "alice", FieldPassword, models.Secret{})
	if s, err := Open(key, "alice", FieldPassword, empty); err != nil || !s.Empty() {
		t.Errorf("empty secret: %v", err)
	}
}

func TestOpenRefused(t *testing.T) {
	key, _ := GenerateKey()
	other, _ := GenerateKey()
	blob, _ := Seal(key, "alice", FieldPassword, secret(alicePass))
	raw, _ := pkgman.Encoding_base64_StdEncoding.DecodeString(blob)
	flip := func(i int) string {
		b := append([]byte(nil), raw...)
		b[i] ^= 1
		return pkgman.Encoding_base64_StdEncoding.EncodeToString(b)
	}
	cases := []struct {
		name, account, field, blob string
		key                        models.Secret
	}{
		{"wrong key", "alice", FieldPassword, blob, other},
		{"other account", "bob", FieldPassword, blob, key},
		{"other field", "alice", FieldKeyPassphrase, blob, key},
		{"nonce changed", "alice", FieldPassword, flip(0), key},
		{"text changed", "alice", FieldPassword, flip(14), key},
		{"tag changed", "alice", FieldPassword, flip(len(raw) - 1), key},
		{"cut short", "alice", FieldPassword, pkgman.Encoding_base64_StdEncoding.EncodeToString(raw[:len(raw)-1]), key},
		{"only a nonce", "alice", FieldPassword, pkgman.Encoding_base64_StdEncoding.EncodeToString(raw[:12]), key},
		{"bad base64", "alice", FieldPassword, "not*base64", key},
		{"empty", "alice", FieldPassword, "", key},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Open(c.key, c.account, c.field, c.blob)
			e := asAppError(t, err)
			if e.ID != "userman.secret_undecryptable" || e.Args["account"] != c.account {
				t.Fatalf("got %s %v", e.ID, e.Args)
			}
			text := errman.Text(e)
			if !pkgman.Strings_Contains(text, "user-reset") {
				t.Errorf("the message does not name user-reset: %q", text)
			}
			noSecrets(t, "the error", text)
		})
	}
}

func TestSealBadInput(t *testing.T) {
	key, _ := GenerateKey()
	_, err := Seal(key, "-bad", FieldPassword, secret(alicePass))
	wantID(t, err, "userman.account_name_bad")
	_, err = Open(key, "", FieldPassword, "x")
	wantID(t, err, "userman.account_name_bad")
	_, err = Seal(secret("short"), "alice", FieldPassword, secret(alicePass))
	wantID(t, err, "errman.internal")
	_, err = Open(secret("short"), "alice", FieldPassword, "x")
	wantID(t, err, "errman.internal")
}
