package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestAskLine(t *testing.T) {
	m := newManager(t, "web1")
	if a, err := m.askLine(ctx(), "Host:"); err != nil || a != "web1" || m.ask.asked[0] != "line: Host:" {
		t.Errorf("%q %v", a, err)
	}
	if _, err := m.askLine(ctx(), "Host:"); err != errStopped {
		t.Errorf("end of input: %v", err)
	}
}

func TestAskSecret(t *testing.T) {
	m := newManager(t, "", " lead", alicePass)
	s, err := m.askSecret(ctx(), "Password:", false)
	if err != nil || string(s.Bytes()) != alicePass {
		t.Fatalf("%v", err)
	}
	screen := m.out.String()
	if !pkgman.Strings_Contains(screen, "It cannot be empty.") || !pkgman.Strings_Contains(screen, "It cannot start with a space.") {
		t.Errorf("screen %q", screen)
	}
	m.answer("")
	if s, err := m.askSecret(ctx(), "Password:", true); err != nil || !s.Empty() {
		t.Errorf("blank allowed: %v", err)
	}
	m.answer("", "", "")
	_, err = m.askSecret(ctx(), "Password:", false)
	wantID(t, err, "userman.too_many_tries")
	m.answer()
	if _, err := m.askSecret(ctx(), "Password:", false); err != errStopped {
		t.Errorf("end of input: %v", err)
	}
	noSecrets(t, "the screen", m.out.String())
}

func TestAskNewSecret(t *testing.T) {
	m := newManager(t, alicePass, bobPass, alicePass, alicePass)
	s, err := m.askNewSecret(ctx(), "Password", false)
	if err != nil || string(s.Bytes()) != alicePass {
		t.Fatalf("%v", err)
	}
	if m.ask.asked[0] != "secret: Password:" || m.ask.asked[1] != "secret: Type it again:" ||
		!pkgman.Strings_Contains(m.out.String(), "They do not match. Try again.") {
		t.Errorf("asked %v", m.ask.asked)
	}
	m.answer("")
	if s, err := m.askNewSecret(ctx(), "Password", true); err != nil || !s.Empty() || m.ask.asked[0] != "secret: Password (Enter = skip):" {
		t.Errorf("skip: %v %v", err, m.ask.asked)
	}
	m.answer("a1", "b1", "a2", "b2", "a3", "b3")
	_, err = m.askNewSecret(ctx(), "Password", false)
	wantID(t, err, "userman.too_many_tries")
	m.answer(alicePass, "!stop")
	if _, err := m.askNewSecret(ctx(), "Password", false); err != errStopped {
		t.Errorf("stopped: %v", err)
	}
	noSecrets(t, "the screen", m.out.String())
}

func TestAskMode(t *testing.T) {
	m := newManager(t, "token", "KEY")
	if mode, err := m.askMode(ctx(), ""); err != nil || mode != models.AuthKey {
		t.Errorf("%v %v", mode, err)
	}
	if !pkgman.Strings_Contains(m.out.String(), "Type password, key or both.") {
		t.Error("no note")
	}
	m.answer("")
	if mode, _ := m.askMode(ctx(), models.AuthBoth); mode != models.AuthBoth || !pkgman.Strings_Contains(m.ask.asked[0], "Enter = keep both") {
		t.Error("keep")
	}
	m.answer("", "", "")
	_, err := m.askMode(ctx(), "")
	wantID(t, err, "userman.too_many_tries")
}

func TestAskUser(t *testing.T) {
	m := newManager(t, "")
	if u, _ := m.askUser(ctx(), "alice", false); u != "alice" || m.ask.asked[0] != "line: SSH username [Enter = alice]:" {
		t.Errorf("%q %v", u, m.ask.asked)
	}
	m.answer("svc fetch", `EXAMPLE\svc-fetch`)
	if u, _ := m.askUser(ctx(), "alice", true); u != `EXAMPLE\svc-fetch` || m.ask.asked[0] != `line: SSH username [Enter = keep "alice"]:` {
		t.Errorf("%q %v", u, m.ask.asked)
	}
	m.answer("a b", "a b", "a b")
	_, err := m.askUser(ctx(), "alice", false)
	wantID(t, err, "userman.too_many_tries")
}

func TestValidSSHUser(t *testing.T) {
	for _, u := range []string{"alice", "svc-fetch", `EXAMPLE\alice`, "alice@example.com", "Alice.Admin", pkgman.Strings_Repeat("a", 64), "é"} {
		if !validSSHUser(u) {
			t.Errorf("%q refused", u)
		}
	}
	for _, u := range []string{"", "a b", "a\tb", "a\nb", "a\x7fb", "a\x00", pkgman.Strings_Repeat("a", 65)} {
		if validSSHUser(u) {
			t.Errorf("%q allowed", u)
		}
	}
}

func TestExpandHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for in, want := range map[string]string{
		"~": home, "~/x": home + "/x", "~/.ssh/id": home + "/.ssh/id",
		"/abs/x": "/abs/x", "rel": "rel", "~alice/x": "~alice/x", "": "",
	} {
		if got := expandHome(in); got != want {
			t.Errorf("expandHome(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestModesAndWipe(t *testing.T) {
	for mode, want := range map[models.AuthMode][2]bool{
		models.AuthPassword: {true, false}, models.AuthKey: {false, true}, models.AuthBoth: {true, true}, "": {false, false},
	} {
		if needsPassword(mode) != want[0] || needsKey(mode) != want[1] {
			t.Errorf("%q", mode)
		}
	}
	held := []byte(alicePass)
	m := map[string]models.Secret{FieldPassword: models.NewSecret(held)}
	wipeAll(m)
	if len(m) != 0 || string(held) != string(make([]byte, len(held))) {
		t.Error("wipeAll")
	}
}
