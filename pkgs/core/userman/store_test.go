package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
)

func TestValidName(t *testing.T) {
	for _, n := range []string{"alice", "A", "0", "_x", "a.b", "a-b", "svc-fetch", "prod_2", "Alice.Admin", pkgman.Strings_Repeat("a", 32)} {
		if !ValidName(n) {
			t.Errorf("%q refused", n)
		}
		if checkName(n) != nil {
			t.Errorf("checkName(%q)", n)
		}
	}
	for _, n := range []string{"", ".a", "-a", "a b", "a@b", "a/b", "..", "a:b", "é", "a\n", pkgman.Strings_Repeat("a", 33)} {
		if ValidName(n) {
			t.Errorf("%q allowed", n)
		}
		e := asAppError(t, checkName(n))
		if e.ID != "userman.account_name_bad" || e.Args["account"] != quoteName(n) {
			t.Errorf("checkName(%q) = %s %v", n, e.ID, e.Args)
		}
	}
}

func TestQuoteName(t *testing.T) {
	if got := quoteName("a\"b\n"); got != `"a\"b\n"` {
		t.Errorf("got %s", got)
	}
	long := quoteName(pkgman.Strings_Repeat("x", 100))
	if long != `"`+pkgman.Strings_Repeat("x", 64)+`..."` {
		t.Errorf("got %s", long)
	}
}
