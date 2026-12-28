package main

import (
	"fetchhost/build/version"
	"fetchhost/pkgs"
)

const (
	mainBranch   = "main"
	branchPrefix = "release-" // release-0.1 holds the patches for 0.1.x
	devPrefix    = "dev."
)

func sameLine(a, b version.Number) bool { return a.Major == b.Major && a.Minor == b.Minor }

// step is where a version fits among the published ones.
type step struct {
	branch string // the branch its commit must be on
	older  bool   // a patch for a version line older than the newest release
	newest string // the newest release, "" when there is none
	after  string // older only: the patch it follows
	before string // older only: the next higher release, which it may not hold
}

// nextStep refuses a version that is not one step above what is published.
// An older line may only get its next patch.
func nextStep(tagged string, published []string) (step, error) {
	want, dev, err := split(tagged)
	if err != nil {
		return step{}, err
	}
	var stable []version.Number
	lastDev := 0
	for _, tag := range published {
		v, ok := pkgman.Strings_CutPrefix(pkgman.Strings_TrimSpace(tag), "v")
		if !ok || !validVersion(v) {
			continue // not a version
		}
		if v == tagged {
			return step{}, pkgman.Errors_New(tagged + " is published already")
		}
		n, d, serr := split(v)
		switch {
		case serr != nil: // some other pre-release
		case d == 0:
			stable = append(stable, n)
		case n == want && d > lastDev:
			lastDev = d
		}
	}

	s, err := place(want, stable)
	if err != nil {
		return step{}, err
	}
	if dev > 0 && dev != lastDev+1 {
		return step{}, pkgman.Errors_New(tagged + " is not the next dev release; that is " +
			want.String() + "-" + devPrefix + pkgman.Strconv_Itoa(lastDev+1))
	}
	return s, nil
}

// place checks X.Y.Z against the published stable versions.
func place(want version.Number, stable []version.Number) (step, error) {
	if len(stable) == 0 {
		if want.String() != version.First {
			return step{}, pkgman.Errors_New("nothing is published yet, so the first version is " + version.First)
		}
		return step{branch: mainBranch}, nil
	}
	pkgman.Sort_Slice(stable, func(i, j int) bool { return stable[i].Less(stable[j]) })
	newest := stable[len(stable)-1]
	stepErr := version.CheckStep(newest, want)
	if stepErr == nil {
		return step{branch: mainBranch, newest: newest.String()}, nil
	}
	if newest.Less(want) || sameLine(want, newest) {
		return step{}, stepErr
	}

	// An older line: only its next patch.
	var last, above *version.Number
	for i, n := range stable {
		if sameLine(n, want) {
			last = &stable[i]
		}
		if above == nil && want.Less(n) {
			above = &stable[i]
		}
	}
	if last == nil {
		return step{}, pkgman.Errors_New(want.String() + " is older than " + newest.String() +
			" and starts a new version line; an older version can only get a patch")
	}
	next := version.Number{Major: last.Major, Minor: last.Minor, Patch: last.Patch + 1}
	if want != next {
		return step{}, pkgman.Errors_New(want.String() + " is not the next patch after " + last.String() + "; that is " + next.String())
	}
	return step{
		branch: branchPrefix + pkgman.Strconv_Itoa(want.Major) + "." + pkgman.Strconv_Itoa(want.Minor),
		older:  true, newest: newest.String(), after: last.String(), before: above.String(),
	}, nil
}

// split reads X.Y.Z or X.Y.Z-dev.N. dev is 0 when there is no dev part.
func split(text string) (n version.Number, dev int, err error) {
	base, pre, hasPre := pkgman.Strings_Cut(text, "-")
	n, err = version.Parse(base)
	if err == nil && hasPre {
		num, ok := pkgman.Strings_CutPrefix(pre, devPrefix)
		dev, err = pkgman.Strconv_Atoi(num)
		if !ok || dev < 1 || pkgman.Strconv_Itoa(dev) != num {
			err = pkgman.Errors_New("bad dev number")
		}
	}
	if err != nil {
		return n, 0, pkgman.Errors_New(pkgman.Strconv_Quote(text) + " is not X.Y.Z or X.Y.Z-dev.N, with N from 1")
	}
	return n, dev, nil
}
