package tools_test

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/tools"
)

var quoteCases = []struct{ in, want string }{
	{"web1", `'web1'`},
	{"", `''`},
	{"two words", `'two words'`},
	{"it's", `'it'\''s'`},
	{"''", `''\'''\'''`},
	{`say "hi"`, `'say "hi"'`},
	{"$HOME", `'$HOME'`},
	{"`id`", "'`id`'"},
	{`a\b\n`, `'a\b\n'`},
	{"line1\nline2", "'line1\nline2'"},
	{"*", `'*'`},
	{"a; rm x", `'a; rm x'`},
	{"true && id", `'true && id'`},
	{"$(id) | > <", `'$(id) | > <'`},
}

func TestShellQuoteText(t *testing.T) {
	for _, c := range quoteCases {
		if got := tools.ShellQuote(c.in); got != c.want {
			t.Errorf("ShellQuote(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

// The real shell must read each quoted word back unchanged. printf is used
// in place of echo, because some shells' echo turns \n into a newline.
func TestShellQuoteRoundTrip(t *testing.T) {
	if _, err := pkgman.OS_Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	for _, c := range quoteCases {
		cmd := pkgman.OS_exec_CommandContext(pkgman.Context_Background(), "/bin/sh", "-c", "printf %s "+tools.ShellQuote(c.in))
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent"}
		out, err := cmd.Output()
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if string(out) != c.in {
			t.Errorf("%q came back as %q", c.in, out)
		}
	}
}
