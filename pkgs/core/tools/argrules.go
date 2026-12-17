package tools

import pkgman "fetchhost/pkgs"

// check looks at a command's arguments. It returns the problem (shown after
// the command name) and an optional reason, or "" when the arguments are fine.
type check func(args []string) (problem, reason string)

// isFlag reports whether a is an option such as -x, -abc or --long.
func isFlag(a string) bool {
	return len(a) > 1 && a[0] == '-'
}

// isShort reports whether a is a group of short options such as -abc.
func isShort(a string) bool {
	return isFlag(a) && a[1] != '-'
}

// flagName drops an "=value" part: --output=x becomes --output.
func flagName(a string) string {
	if eq := pkgman.Strings_IndexByte(a, '='); eq > 0 {
		return a[:eq]
	}
	return a
}

// options returns the arguments before "--". Only use it to require an option:
// "--" may be the value of another option, so checks that refuse look at every argument.
func options(args []string) []string {
	for i, a := range args {
		if a == "--" {
			return args[:i]
		}
	}
	return args
}

// all runs several checks and returns the first problem.
func all(checks ...check) check {
	return func(args []string) (string, string) {
		for _, c := range checks {
			if p, r := c(args); p != "" {
				return p, r
			}
		}
		return "", ""
	}
}

// denyFlags refuses short options holding any of the letters, and the long
// options in full or shortened (--out is taken as --output). When a safe option
// is the start of an unsafe one, use denyPrefixes for the unsafe one instead.
func denyFlags(letters string, long ...string) check {
	return func(args []string) (string, string) {
		for _, a := range args {
			switch {
			case isShort(a):
				for j := 1; j < len(a); j++ {
					if pkgman.Strings_IndexByte(letters, a[j]) >= 0 {
						return a, ""
					}
				}
			case isFlag(a) && len(a) > 2:
				for _, l := range long {
					if pkgman.Strings_HasPrefix(l, flagName(a)) {
						return a, ""
					}
				}
			}
		}
		return "", ""
	}
}

// denyPrefixes refuses any argument that starts with one of the prefixes.
func denyPrefixes(prefixes ...string) check {
	return func(args []string) (string, string) {
		for _, a := range args {
			for _, p := range prefixes {
				if pkgman.Strings_HasPrefix(a, p) {
					return a, ""
				}
			}
		}
		return "", ""
	}
}

// denyText refuses any argument that contains one of the parts.
func denyText(parts ...string) check {
	return func(args []string) (string, string) {
		for _, a := range args {
			for _, p := range parts {
				if pkgman.Strings_Contains(a, p) {
					return a, ""
				}
			}
		}
		return "", ""
	}
}

// denyWords refuses any argument equal to one of the words.
func denyWords(words ...string) check {
	set := wordSet(words...)
	return func(args []string) (string, string) {
		for _, a := range args {
			if set[a] {
				return a, ""
			}
		}
		return "", ""
	}
}

// onlyFlags allows only the listed short letters and long options, written in full.
func onlyFlags(letters string, long ...string) check {
	longSet := wordSet(long...)
	return func(args []string) (string, string) {
		for _, a := range args {
			switch {
			case isShort(a):
				for j := 1; j < len(a); j++ {
					if pkgman.Strings_IndexByte(letters, a[j]) < 0 {
						return a, ""
					}
				}
			case isFlag(a) && len(a) > 2 && !longSet[flagName(a)]:
				return a, ""
			}
		}
		return "", ""
	}
}

// needFlag requires at least one short letter or long option from the list.
func needFlag(letters string, long ...string) check {
	longSet := wordSet(long...)
	return func(args []string) (string, string) {
		for _, a := range options(args) {
			if isShort(a) {
				for j := 1; j < len(a); j++ {
					if pkgman.Strings_IndexByte(letters, a[j]) >= 0 {
						return "", ""
					}
				}
			} else if isFlag(a) && longSet[flagName(a)] {
				return "", ""
			}
		}
		return "(missing a read-only option)", ""
	}
}

// maxArgs allows at most n plain arguments. Values of valueFlags do not count.
// Wildcards are refused because one can expand into several arguments.
func maxArgs(n int, valueFlags ...string) check {
	vals := wordSet(valueFlags...)
	return func(args []string) (string, string) {
		count, dashes := 0, false
		for i := 0; i < len(args); i++ {
			a := args[i]
			switch {
			case !dashes && a == "--":
				dashes = true
			case !dashes && isFlag(a):
				if vals[a] {
					i++
				}
			default:
				if count++; count > n || hasWildcard(a) {
					return a, ""
				}
			}
		}
		return "", ""
	}
}

func hasWildcard(a string) bool {
	return pkgman.Strings_IndexByte(a, '*') >= 0 || pkgman.Strings_IndexByte(a, '?') >= 0 ||
		pkgman.Strings_IndexByte(a, '[') >= 0
}

// wordTree lists the words allowed at each level of a command such as
// "ip route show". Words match in full, so a shortened write word is refused.
// A nil entry allows anything after it; an empty one allows nothing more.
type wordTree map[string]wordTree

// treeCheck allows the listed options and then only words from the tree.
func treeCheck(noVal, withVal map[string]bool, tree wordTree) check {
	return func(args []string) (string, string) {
		i, bad := skipOptions(args, 0, noVal, withVal)
		if bad != "" {
			return bad, ""
		}
		path := ""
		for t := tree; t != nil && i < len(args); i++ {
			next, ok := t[args[i]]
			if !ok {
				return path + args[i], ""
			}
			path += args[i] + " "
			t = next
		}
		return "", ""
	}
}

// verbSpec describes a command that takes a subcommand, such as systemctl status.
// Options before the subcommand must be listed, so their values cannot be
// mistaken for the subcommand.
type verbSpec struct {
	noVal, withVal       map[string]bool // options allowed before the subcommand
	verbs                map[string]map[string]bool
	needVerb             bool            // the command is interactive without one
	subNoVal, subWithVal map[string]bool // options allowed between a group and its subcommand
}

// sub marks a subcommand that has its own allowed subcommands.
func sub(words ...string) map[string]bool { return wordSet(words...) }

// verbs builds a subcommand table where no entry has its own subcommands.
func verbs(words ...string) map[string]map[string]bool {
	m := make(map[string]map[string]bool, len(words))
	for _, w := range words {
		m[w] = nil
	}
	return m
}

// skipOptions moves past listed options from i. It returns the index of the
// first plain argument, or the unknown option.
func skipOptions(args []string, i int, noVal, withVal map[string]bool) (int, string) {
	for i < len(args) {
		a := args[i]
		if a == "--" {
			return i + 1, ""
		}
		if !isFlag(a) {
			return i, ""
		}
		name := flagName(a)
		switch {
		case withVal[name]:
			if name == a {
				i++
			}
		case noVal[name]:
		default:
			return i, a
		}
		i++
	}
	return i, ""
}

func (v verbSpec) check(args []string) (string, string) {
	i, bad := skipOptions(args, 0, v.noVal, v.withVal)
	if bad != "" {
		return bad, ""
	}
	if i >= len(args) {
		if v.needVerb {
			return "(missing a subcommand)", ""
		}
		return "", ""
	}
	verb := args[i]
	subs, ok := v.verbs[verb]
	if !ok {
		return verb, ""
	}
	if subs == nil {
		return "", ""
	}
	j, bad := skipOptions(args, i+1, v.subNoVal, v.subWithVal)
	if bad != "" {
		return verb + " " + bad, ""
	}
	if j < len(args) && !subs[args[j]] {
		return verb + " " + args[j], ""
	}
	return "", ""
}
