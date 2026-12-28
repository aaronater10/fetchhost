package version

import (
	"testing"

	"fetchhost/pkgs"
)

func TestParse(t *testing.T) {
	if n, err := Parse("1.20.3"); err != nil || n != (Number{1, 20, 3}) {
		t.Errorf("%v %v", n, err)
	}
	for _, bad := range []string{"", "1", "1.2", "1.2.3.x", "v1.2.3", "01.2.3", "1.+2.3", "1.-2.3", "1.2.3-dev.1", "1.2.x", "1.2.99999999999999999999"} {
		if n, err := Parse(bad); err == nil {
			t.Errorf("%q gave %v", bad, n)
		}
	}
}

func TestLess(t *testing.T) {
	order := pkgman.Strings_Fields("0.1.2 0.1.10 0.2.0 1.0.0 1.0.1")
	for i, a := range order {
		for j, b := range order {
			x, _ := Parse(a)
			y, _ := Parse(b)
			if x.Less(y) != (i < j) {
				t.Errorf("%s %s", a, b)
			}
		}
	}
}

func TestCheckStep(t *testing.T) {
	old := Number{0, 1, 5}
	for want, ok := range map[string]bool{"0.1.6": true, "0.2.0": true, "1.0.0": true,
		"0.1.5": false, "0.1.4": false, "0.1.7": false, "0.2.5": false, "0.3.0": false, "1.1.0": false, "2.0.0": false} {
		n, _ := Parse(want)
		if err := CheckStep(old, n); (err == nil) != ok {
			t.Errorf("%s: %v", want, err)
		}
	}
}
