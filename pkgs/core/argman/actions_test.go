package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// items shows a parsed action as name:type[:g] per item.
func items(a models.ParsedAction) string {
	var out []string
	for _, it := range a.Items {
		s := it.Name + ":" + it.Type.String()
		if it.IsGlobalType {
			s += ":g"
		}
		out = append(out, s)
	}
	return pkgman.Strings_Join(out, " ")
}

func TestParseAction(t *testing.T) {
	cases := map[string]string{
		"uptime":           "uptime:normal",
		" uptime , df ,":   "uptime:normal df:normal",
		"UPTIME":           "UPTIME:normal",
		"dISK":             "disk:normal",
		"Disk":             "Disk:normal",
		"raw=uptime":       "uptime:raw:g",
		"json=uptime,df":   "uptime:json:g df:json:g",
		"yaml=a,b":         "a:yaml:g b:yaml:g",
		"csv=a":            "a:csv:g",
		"uptime,df=json":   "uptime:json:g df:json:g",
		"a,b=raw":          "a:raw:g b:raw:g",
		"a=csv":            "a:csv:g",
		"json-uptime,df":   "uptime:json df:normal",
		"raw-a,yaml-b":     "a:raw b:yaml",
		"csv-a":            "a:csv",
		"json=a,yaml=b":    "a:json:g b:json:g",
		"json=a,b=yaml":    "a:json:g b:json:g",
		"csv=a,json-b":     "a:csv:g b:csv:g",
		"JSON=a":           "JSON=a:normal",
		"a=json,b":         "a=json:normal b:normal",
		"normal=a":         "normal=a:normal",
		"normal-a":         "normal-a:normal",
		"toml=a":           "toml=a:normal",
		"xml-a":            "xml-a:normal",
		"json-yaml-a":      "yaml-a:json",
		"db-update":        "db-update:normal",
		"json=a=yaml":      "a=yaml:json:g",
		"a-json":           "a-json:normal",
		"user-add,raw-b=c": "user-add:normal b=c:raw",
	}
	for in, want := range cases {
		got, err := ParseAction(in)
		if err != nil || items(got) != want {
			t.Errorf("ParseAction(%q) = %q %v, want %q", in, items(got), err, want)
		}
	}
	// The typed form is kept as typed after case rules.
	got, _ := ParseAction("JSON-Up, json-ip")
	if got.Items[0].Typed != "JSON-Up" || got.Items[1].Typed != "json-ip" {
		t.Errorf("typed %+v", got.Items)
	}
	got, _ = ParseAction("Json-UP")
	if got.Items[0].Typed != "Json-UP" || got.Items[0].Name != "Json-UP" {
		t.Errorf("section-like %+v", got.Items)
	}
}

func TestParseActionErrors(t *testing.T) {
	for _, in := range []string{"", ",", " , ,", "\t"} {
		_, err := ParseAction(in)
		wantID(t, err, "argman.usage")
		if err.Args["usage"] == "" {
			t.Error("usage block missing")
		}
	}
	for in, item := range map[string]string{
		"json=": "json=", "=json": "=json", "json-": "json-", "a,json=": "json=", "raw-,b": "raw-",
	} {
		_, err := ParseAction(in)
		wantID(t, err, "argman.cmd_not_exist")
		if err.Args["item"] != item {
			t.Errorf("%q names %q", in, err.Args["item"])
		}
	}
}

func TestNormalizeAction(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "abc": "abc", "ABC": "ABC", "aBC": "abc", "Disk": "Disk", "json=UP": "json=up", "1A": "1a", "_X": "_x",
	} {
		got := NormalizeAction(in)
		if got != want || NormalizeAction(got) != got {
			t.Errorf("NormalizeAction(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCutHelpers(t *testing.T) {
	type cut struct {
		name   string
		format models.ResponseType
	}
	pre := map[string]cut{
		"json=a": {"a", models.ResponseJSON}, "raw-a": {"raw-a", models.ResponseNormal},
		"=a": {"=a", models.ResponseNormal}, "x=a": {"x=a", models.ResponseNormal}, "csv=": {"", models.ResponseCSV},
		"normal=a": {"normal=a", models.ResponseNormal}, "a": {"a", models.ResponseNormal},
	}
	for in, want := range pre {
		if n, f := cutPrefix(in, '='); n != want.name || f != want.format {
			t.Errorf("cutPrefix(%q) = %q %v", in, n, f)
		}
	}
	if n, f := cutPrefix("yaml-a", '-'); n != "a" || f != models.ResponseYAML {
		t.Errorf("cutPrefix dash = %q %v", n, f)
	}
	suf := map[string]cut{
		"a=json": {"a", models.ResponseJSON}, "a=b=raw": {"a=b", models.ResponseRaw}, "=yaml": {"", models.ResponseYAML},
		"a=x": {"a=x", models.ResponseNormal}, "a=normal": {"a=normal", models.ResponseNormal}, "a": {"a", models.ResponseNormal},
	}
	for in, want := range suf {
		if n, f := cutSuffix(in); n != want.name || f != want.format {
			t.Errorf("cutSuffix(%q) = %q %v", in, n, f)
		}
	}
	for in, ok := range map[string]bool{"raw": true, "json": true, "yaml": true, "csv": true, "normal": false, "JSON": false, "toml": false, "": false} {
		if _, got := formatName(in); got != ok {
			t.Errorf("formatName(%q) = %v", in, got)
		}
	}
}
