// Package version holds the version rules the app and DB releases share.
package version

import (
	"fetchhost/pkgs"
)

// First is the first version of anything.
const First = "0.1.0"

// Number is X.Y.Z.
type Number struct{ Major, Minor, Patch int }

func (n Number) String() string {
	return pkgman.Fmt_Sprintf("%d.%d.%d", n.Major, n.Minor, n.Patch)
}

// Less reports if n is lower than o.
func (n Number) Less(o Number) bool {
	if n.Major != o.Major {
		return n.Major < o.Major
	}
	if n.Minor != o.Minor {
		return n.Minor < o.Minor
	}
	return n.Patch < o.Patch
}

// Parse reads X.Y.Z, with no leading zeros and nothing after it.
func Parse(text string) (Number, error) {
	var n Number
	bad := pkgman.Errors_New(pkgman.Strconv_Quote(text) + " is not a version such as 0.2.0")
	parts := pkgman.Strings_Split(text, ".")
	if len(parts) != 3 {
		return n, bad
	}
	for i, p := range []*int{&n.Major, &n.Minor, &n.Patch} {
		v, err := pkgman.Strconv_Atoi(parts[i])
		if err != nil {
			return Number{}, bad
		}
		*p = v
	}
	if n.String() != text || n.Major < 0 || n.Minor < 0 || n.Patch < 0 {
		return Number{}, bad
	}
	return n, nil
}

// CheckStep refuses want unless it is one step above old: the next patch,
// minor or major number, with the numbers after it back at 0.
func CheckStep(old, want Number) error {
	patch := Number{old.Major, old.Minor, old.Patch + 1}
	minor := Number{old.Major, old.Minor + 1, 0}
	major := Number{old.Major + 1, 0, 0}
	if want == patch || want == minor || want == major {
		return nil
	}
	return pkgman.Errors_New(want.String() + " is not one step above " + old.String() +
		"; use " + patch.String() + ", " + minor.String() + " or " + major.String())
}
