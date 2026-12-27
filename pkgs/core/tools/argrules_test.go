package tools

import "testing"

// The rule builders are not exported, so these tests sit inside the package.

type ruleCase struct {
	args    []string
	problem string // "" means allowed
}

func a(args ...string) []string { return args }

func runRule(t *testing.T, name string, c check, cases []ruleCase) {
	t.Helper()
	for _, rc := range cases {
		if p, _ := c(rc.args); p != rc.problem {
			t.Errorf("%s %q: problem %q, want %q", name, rc.args, p, rc.problem)
		}
	}
}

func TestFlagHelpers(t *testing.T) {
	flags := map[string][2]bool{ // isFlag, isShort
		"-a": {true, true}, "-abc": {true, true}, "--long": {true, false},
		"-": {false, false}, "file": {false, false}, "": {false, false}, "--": {true, false},
	}
	for in, want := range flags {
		if isFlag(in) != want[0] || isShort(in) != want[1] {
			t.Errorf("%q: isFlag %v isShort %v, want %v", in, isFlag(in), isShort(in), want)
		}
	}
	names := map[string]string{"--output=x": "--output", "--output": "--output", "=x": "=x", "-o": "-o"}
	for in, want := range names {
		if got := flagName(in); got != want {
			t.Errorf("flagName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := options(a("-l", "--", "-x")); len(got) != 1 || got[0] != "-l" {
		t.Errorf("options stops at --: %q", got)
	}
	if got := options(a("-l", "x")); len(got) != 2 {
		t.Errorf("options without --: %q", got)
	}
	for in, want := range map[string]bool{"a*": true, "a?": true, "[ab]": true, "plain": false} {
		if hasWildcard(in) != want {
			t.Errorf("hasWildcard(%q) != %v", in, want)
		}
	}
}

func TestAll(t *testing.T) {
	c := all(denyWords("x"), denyWords("y"))
	runRule(t, "all", c, []ruleCase{
		{a("a", "b"), ""},
		{a("y", "x"), "x"}, // first check wins
		{a("y"), "y"},
	})
	runRule(t, "empty all", all(), []ruleCase{{a("anything"), ""}})
}

func TestDenyFlags(t *testing.T) {
	c := denyFlags("o", "--output", "--compress-program")
	runRule(t, "denyFlags", c, []ruleCase{
		{a("-n", "file"), ""},
		{a("-o", "x"), "-o"},
		{a("-no"), "-no"}, // inside a group
		{a("--output=x"), "--output=x"},
		{a("--out"), "--out"},   // a shortened long option
		{a("--comp"), "--comp"}, // matches the second long option
		{a("--numeric"), ""},    // not a start of a refused option
		{a("--", "-o"), "-o"},   // refused even after --
		{a("-"), ""},            // stdin
	})
	runRule(t, "long only", denyFlags("", "--config"), []ruleCase{{a("-c"), ""}, {a("--config=x"), "--config=x"}})
}

func TestDenyPrefixesTextWords(t *testing.T) {
	runRule(t, "denyPrefixes", denyPrefixes("--dump-"), []ruleCase{
		{a("--type", "1"), ""},
		{a("--dump-bin", "x"), "--dump-bin"},
		{a("x--dump-"), ""},
	})
	runRule(t, "denyText", denyText(",reset", "%("), []ruleCase{
		{a("-l", "error"), ""},
		{a("-l", "selftest,reset"), "selftest,reset"},
		{a("--qf", "%(id)"), "%(id)"},
	})
	runRule(t, "denyWords", denyWords("-delete", "-exec"), []ruleCase{
		{a("/var", "-name", "x"), ""},
		{a("/var", "-delete"), "-delete"},
		{a("-exec"), "-exec"},
		{a("-executable"), ""}, // whole words only
	})
}

func TestOnlyFlags(t *testing.T) {
	c := onlyFlags("lu", "--list")
	runRule(t, "onlyFlags", c, []ruleCase{
		{a("-l"), ""},
		{a("-lu", "alice"), ""},
		{a("--list"), ""},
		{a("--list=x"), ""},
		{a("-r"), "-r"},
		{a("-lr"), "-lr"},
		{a("--lis"), "--lis"}, // long options must be written in full
		{a("--remove"), "--remove"},
		{a("plain"), ""},
	})
}

func TestNeedFlag(t *testing.T) {
	c := needFlag("l", "--list")
	runRule(t, "needFlag", c, []ruleCase{
		{a("-l"), ""},
		{a("-ul"), ""},
		{a("--list"), ""},
		{a(), "(missing a read-only option)"},
		{a("-u", "alice"), "(missing a read-only option)"},
		{a("--", "-l"), "(missing a read-only option)"}, // after -- it is not an option
	})
}

func TestMaxArgs(t *testing.T) {
	c := maxArgs(1, "-f")
	runRule(t, "maxArgs", c, []ruleCase{
		{a(), ""},
		{a("in.txt"), ""},
		{a("-c", "in.txt"), ""},
		{a("-f", "2", "in.txt"), ""}, // the value of -f does not count
		{a("in.txt", "out.txt"), "out.txt"},
		{a("*.txt"), "*.txt"},
		{a("--", "-x", "y"), "y"}, // after -- everything counts
	})
	runRule(t, "maxArgs 0", maxArgs(0), []ruleCase{{a("-a"), ""}, {a("x"), "x"}})
}

func TestWordsAndVerbs(t *testing.T) {
	v := verbs("list", "show")
	if _, ok := v["list"]; !ok || v["list"] != nil || len(v) != 2 {
		t.Errorf("verbs: %v", v)
	}
	s := sub("ls", "inspect")
	if !s["ls"] || !s["inspect"] || s["rm"] {
		t.Errorf("sub: %v", s)
	}
}

func TestSkipOptions(t *testing.T) {
	noVal, withVal := wordSet("-q"), wordSet("-n", "--namespace")
	cases := []struct {
		args []string
		i    int
		bad  string
	}{
		{a("get"), 0, ""},
		{a("-q", "get"), 1, ""},
		{a("-n", "prod", "get"), 2, ""},
		{a("--namespace=prod", "get"), 1, ""},
		{a("--", "-x"), 1, ""},
		{a("-x", "get"), 0, "-x"},
		{a("-q"), 1, ""},
	}
	for _, c := range cases {
		i, bad := skipOptions(c.args, 0, noVal, withVal)
		if i != c.i || bad != c.bad {
			t.Errorf("%q: got (%d, %q), want (%d, %q)", c.args, i, bad, c.i, c.bad)
		}
	}
}

func TestTreeCheck(t *testing.T) {
	tree := wordTree{
		"route": wordTree{"show": nil, "get": nil},
		"radio": wordTree{"all": wordTree{}},
		"help":  nil,
	}
	c := treeCheck(wordSet("-4"), wordSet("-n"), tree)
	runRule(t, "treeCheck", c, []ruleCase{
		{a(), ""},
		{a("route"), ""},
		{a("-4", "route", "show", "dev", "eth0"), ""}, // nil allows anything after
		{a("-n", "prod", "route", "get", "1"), ""},
		{a("route", "add"), "route add"},
		{a("route", "sh"), "route sh"}, // words match in full
		{a("radio", "all"), ""},
		{a("radio", "all", "off"), "radio all off"}, // an empty level allows nothing more
		{a("link"), "link"},
		{a("-x", "route"), "-x"},
		{a("help", "me"), ""},
	})
}

func TestVerbSpec(t *testing.T) {
	v := verbSpec{
		noVal:      wordSet("--all"),
		withVal:    wordSet("-H"),
		verbs:      map[string]map[string]bool{"ps": nil, "image": sub("ls", "inspect")},
		subNoVal:   wordSet("-q"),
		subWithVal: wordSet("-f"),
	}
	runRule(t, "verbSpec", v.check, []ruleCase{
		{a(), ""},
		{a("ps", "-a"), ""},
		{a("--all", "ps"), ""},
		{a("-H", "web1", "ps"), ""},
		{a("rm", "x"), "rm"},
		{a("--rm"), "--rm"},
		{a("image", "ls"), ""},
		{a("image"), ""},
		{a("image", "-q", "ls"), ""},
		{a("image", "-f", "x", "inspect"), ""},
		{a("image", "rm"), "image rm"},
		{a("image", "--force", "ls"), "image --force"},
	})
	v.needVerb = true
	runRule(t, "needVerb", v.check, []ruleCase{
		{a(), "(missing a subcommand)"},
		{a("--all"), "(missing a subcommand)"},
		{a("ps"), ""},
	})
}
