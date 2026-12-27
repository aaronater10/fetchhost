package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// labels shows targets as index:account@host:port raw.
func labels(ts []models.Target) string {
	var out []string
	for _, t := range ts {
		out = append(out, pkgman.Fmt_Sprintf("%d:%s@%s:%d=%s", t.Index, t.Account, t.Host, t.Port, t.Raw))
	}
	return pkgman.Strings_Join(out, " ")
}

func TestParseTargets(t *testing.T) {
	cases := map[string]string{
		"":                          "",
		" , ,":                      "",
		"web1":                      "0:@web1:0=web1",
		"WEB1.Example.com":          "0:@web1.example.com:0=WEB1.Example.com",
		"Alice@WEB1:2200":           "0:Alice@web1:2200=Alice@WEB1:2200",
		"web1:1,web2:65535":         "0:@web1:1=web1:1 1:@web2:65535=web2:65535",
		" web1 , ,web2 ,":           "0:@web1:0=web1 1:@web2:0=web2",
		"web1,web1":                 "0:@web1:0=web1 1:@web1:0=web1",
		"my_host-1.local":           "0:@my_host-1.local:0=my_host-1.local",
		"[fe80::1]":                 "0:@fe80::1:0=[fe80::1]",
		"[FE80::A]:22":              "0:@fe80::a:22=[FE80::A]:22",
		"alice@[fe80::1%eth0]:2200": "0:alice@fe80::1%eth0:2200=alice@[fe80::1%eth0]:2200",
		"[::1]":                     "0:@::1:0=[::1]",
		"web=3":                     "0:@web1:0=web=3 1:@web2:0=web=3 2:@web3:0=web=3",
		"web=0":                     "0:@web1:0=web=0",
		"web=1":                     "0:@web1:0=web=1",
		"web=03":                    "0:@web01:0=web=03 1:@web02:0=web=03 2:@web03:0=web=03",
		"web=2-4":                   "0:@web2:0=web=2-4 1:@web3:0=web=2-4 2:@web4:0=web=2-4",
		"web=08-10":                 "0:@web08:0=web=08-10 1:@web09:0=web=08-10 2:@web10:0=web=08-10",
		"web=5-5":                   "0:@web5:0=web=5-5",
		"web=0-1":                   "0:@web0:0=web=0-1 1:@web1:0=web=0-1",
		"alice@Web=2:2200":          "0:alice@web1:2200=alice@Web=2:2200 1:alice@web2:2200=alice@Web=2:2200",
		"db1,web=2,db2":             "0:@db1:0=db1 1:@web1:0=web=2 2:@web2:0=web=2 3:@db2:0=db2",
	}
	for in, want := range cases {
		got, err := ParseTargets(in, 100)
		if err != nil || labels(got) != want {
			t.Errorf("ParseTargets(%q) =\n %q %v\nwant %q", in, labels(got), err, want)
		}
	}
}

func TestParseTargetsMax(t *testing.T) {
	ok := map[string]int{"web=3": 3, "web1,web2,web3": 3, "web1,web=2": 3, "web=2-4": 3, "": 0}
	for in, max := range ok {
		if got, err := ParseTargets(in, max); err != nil {
			t.Errorf("%q max %d: %v", in, max, err)
		} else if len(got) > max {
			t.Errorf("%q gave %d", in, len(got))
		}
	}
	over := map[string]int{
		"web=4": 3, "web1,web2,web3,web4": 3, "web1,web=3": 3, "web=1-4": 3, "web1": 0,
		"web=99999999999999999999": 10000, "web=1-99999999999999999999": 10000, "web=1-9999999": 10000,
	}
	for in, max := range over {
		_, err := ParseTargets(in, max)
		wantID(t, err, "argman.too_many_targets")
		if err.Args["max"] != pkgman.Strconv_Itoa(max) {
			t.Errorf("%q: max %q", in, err.Args["max"])
		}
	}
}

func TestParseTargetsErrors(t *testing.T) {
	cases := map[string]string{
		"@web1":          "argman.target_syntax",
		"alice@bob@web1": "argman.target_syntax",
		"alice@":         "argman.target_syntax",
		"web 1":          "argman.target_syntax",
		"web1:0":         "argman.target_syntax",
		"web1:65536":     "argman.target_syntax",
		"web1:":          "argman.target_syntax",
		"web1:abc":       "argman.target_syntax",
		"web1:22:33":     "argman.target_syntax",
		"web:2200=3":     "argman.target_syntax",
		".web":           "argman.target_syntax",
		"-web":           "argman.target_syntax",
		"=3":             "argman.target_syntax",
		":22":            "argman.target_syntax",
		"web/1":          "argman.target_syntax",
		"wéb1":           "argman.target_syntax",
		"[fe80::1":       "argman.target_syntax",
		"[web1]":         "argman.target_syntax",
		"[fe80::1]x":     "argman.target_syntax",
		"[fe80::1]:0":    "argman.target_syntax",
		"[fe80::1]:":     "argman.target_syntax",
		"[fe80::1]=3":    "argman.target_syntax",
		"[fe80::1%]":     "argman.target_syntax",
		"[fe80::1%a b]":  "argman.target_syntax",
		"[]":             "argman.target_syntax",
		"web1=":          "argman.opt_bad",
		"web=a":          "argman.opt_bad",
		"web=+3":         "argman.opt_bad",
		"web=1-b":        "argman.opt_range_values",
		"web=-3":         "argman.opt_range_values",
		"web=3-":         "argman.opt_range_values",
		"web=1-2-3":      "argman.opt_range_values",
		"web=5-2":        "argman.opt_range_order",
		"web=1=2":        "argman.opt_dup_specifier",
	}
	for in, id := range cases {
		entry := "web0," + in + ",web9"
		_, err := ParseTargets(entry, 100)
		if err == nil || err.ID != id || err.Args["target"] != pkgman.Strings_TrimSpace(in) {
			t.Errorf("ParseTargets(%q) = %v %v, want %s naming %q", entry, err, errArgs(err), id, in)
		}
	}
}

func errArgs(err *models.AppError) map[string]string {
	if err == nil {
		return nil
	}
	return err.Args
}

func TestTargetHelpers(t *testing.T) {
	for in, want := range map[string]int{"1": 1, "22": 22, "65535": 65535} {
		if n, ok := parsePort(in); !ok || n != want {
			t.Errorf("parsePort(%q)", in)
		}
	}
	for _, in := range []string{"", "0", "65536", "-1", "+1", "2 2", "99999999999999999999"} {
		if _, ok := parsePort(in); ok {
			t.Errorf("parsePort(%q) allowed", in)
		}
	}
	for in, want := range map[string]string{"::1": "::1", "FE80::1": "fe80::1", "fe80::1%Eth0": "fe80::1%Eth0"} {
		if got, ok := parseIPv6(in); !ok || got != want {
			t.Errorf("parseIPv6(%q) = %q", in, got)
		}
	}
	for _, in := range []string{"", "web1", "fe80::1%", "fe80::zz", "1.2.3"} {
		if _, ok := parseIPv6(in); ok {
			t.Errorf("parseIPv6(%q) allowed", in)
		}
	}
	for in, ok := range map[string]bool{"a": true, "A.b-c_d": true, "1": true, "": false, ".a": false, "-a": false, "a b": false, "a:b": false, "a@b": false} {
		if isHost(in) != ok {
			t.Errorf("isHost(%q)", in)
		}
	}
	for in, ok := range map[string]bool{"0": true, "123": true, "": false, "1a": false, "-1": false} {
		if isDigits(in) != ok {
			t.Errorf("isDigits(%q)", in)
		}
	}
}
