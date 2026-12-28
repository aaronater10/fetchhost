// Command covercheck compares a coverage profile with the floors file and
// fails when anything is below its floor.
//
//	go test -coverprofile=cover.out ./...
//	go run ./build/covercheck cover.out build/coverage-floors.txt
package main

import (
	"fetchhost/build/signkit"
	"fetchhost/pkgs"
)

const (
	modulePrefix = "fetchhost/"
	overall      = "overall"
)

func main() {
	pkgman.OS_Exit(signkit.Main("covercheck", run))
}

func run(args []string, out pkgman.IO_Writer) error {
	if len(args) != 2 {
		return pkgman.Errors_New("usage: covercheck <coverage profile> <floors file>")
	}
	profile, err := pkgman.OS_ReadFile(args[0])
	if err != nil {
		return err
	}
	floors, err := pkgman.OS_ReadFile(args[1])
	if err != nil {
		return err
	}
	return compare(string(profile), string(floors), out)
}

type count struct{ total, covered int }

func (c count) percent() float64 { return 100 * float64(c.covered) / float64(c.total) }

func compare(profile, floors string, out pkgman.IO_Writer) error {
	counts, err := readProfile(profile)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	low := 0
	for n, line := range pkgman.Strings_Split(floors, "\n") {
		text, _, _ := pkgman.Strings_Cut(line, "#")
		f := pkgman.Strings_Fields(text)
		if len(f) == 0 {
			continue
		}
		floor := 0
		if len(f) == 2 {
			floor, err = pkgman.Strconv_Atoi(f[1])
		}
		if len(f) != 2 || err != nil || floor < 0 || floor > 100 || seen[f[0]] {
			return pkgman.Errors_New("floors file line " + pkgman.Strconv_Itoa(n+1) + " is not \"<package or overall> <percent>\", or lists a name twice")
		}
		seen[f[0]] = true
		c, ok := counts[f[0]]
		if !ok || c.total == 0 {
			return pkgman.Errors_New(f[0] + " has a floor but is not in the coverage profile")
		}
		verdict := "ok"
		if c.covered*100 < floor*c.total {
			verdict = "BELOW THE FLOOR"
			low++
		}
		pkgman.Fmt_Fprintln(out, pkgman.Fmt_Sprintf("%-22s %5.1f%%  floor %3d%%  %s", f[0], c.percent(), floor, verdict))
	}
	if !seen[overall] {
		return pkgman.Errors_New("the floors file has no \"" + overall + "\" line")
	}
	if low > 0 {
		return pkgman.Errors_New(pkgman.Strconv_Itoa(low) + " below the coverage floor")
	}
	return nil
}

// readProfile adds up the statements of each package and of everything.
func readProfile(text string) (map[string]count, error) {
	lines := pkgman.Strings_Split(pkgman.Strings_TrimSpace(text), "\n")
	if !pkgman.Strings_HasPrefix(lines[0], "mode: ") {
		return nil, pkgman.Errors_New("that is not a coverage profile")
	}
	type block struct {
		pkg     string
		size    int
		covered bool
	}
	blocks := map[string]block{} // a block can be listed by more than one test run
	for _, line := range lines[1:] {
		f := pkgman.Strings_Fields(line)
		if len(f) != 3 {
			return nil, pkgman.Errors_New("the coverage profile has a bad line")
		}
		size, err1 := pkgman.Strconv_Atoi(f[1])
		hits, err2 := pkgman.Strconv_Atoi(f[2])
		slash := pkgman.Strings_LastIndexByte(f[0], '/')
		if err1 != nil || err2 != nil || slash < 0 {
			return nil, pkgman.Errors_New("the coverage profile has a bad line")
		}
		pkg := pkgman.Strings_TrimPrefix(f[0][:slash], modulePrefix)
		blocks[f[0]] = block{pkg, size, hits > 0 || blocks[f[0]].covered}
	}
	counts := map[string]count{}
	for _, b := range blocks {
		for _, name := range []string{b.pkg, overall} {
			c := counts[name]
			c.total += b.size
			if b.covered {
				c.covered += b.size
			}
			counts[name] = c
		}
	}
	return counts, nil
}
