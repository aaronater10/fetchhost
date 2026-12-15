package tools

import pkgman "fetchhost/pkgs"

// sedCheck allows sed only with scripts that print, delete or substitute.
// In-place editing, script files, and the w and e commands are refused.
func sedCheck(args []string) (string, string) {
	var scripts []string
	plain := []string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			plain = append(plain, args[i+1:]...)
			i = len(args)
		case a == "-e" || a == "--expression":
			if i+1 >= len(args) {
				return a, ""
			}
			scripts = append(scripts, args[i+1])
			i++
		case pkgman.Strings_HasPrefix(a, "--expression="):
			scripts = append(scripts, a[len("--expression="):])
		case a == "-l" || a == "--line-length":
			i++
		case pkgman.Strings_HasPrefix(a, "--line-length="):
		case isShort(a):
			for j := 1; j < len(a); j++ {
				c := a[j]
				if c == 'e' {
					if j+1 < len(a) {
						scripts = append(scripts, a[j+1:])
					} else if i+1 < len(args) {
						scripts = append(scripts, args[i+1])
						i++
					} else {
						return a, ""
					}
					break
				}
				if pkgman.Strings_IndexByte("nrEsuz", c) < 0 {
					return a, ""
				}
			}
		case isFlag(a):
			switch a {
			case "--quiet", "--silent", "--regexp-extended", "--separate", "--unbuffered",
				"--null-data", "--posix", "--debug", "--sandbox":
			default:
				return a, ""
			}
		default:
			plain = append(plain, a)
		}
	}
	if len(scripts) == 0 {
		if len(plain) == 0 {
			return "(missing a script)", ""
		}
		scripts = plain[:1]
	}
	for _, s := range scripts {
		if !sedScriptOK(s) {
			return s, reasonScript
		}
	}
	return "", ""
}

// sedScriptOK accepts scripts made of addresses and the commands
// s y p P d D = l n N g G h H x z q Q b t T : and { }.
func sedScriptOK(s string) bool {
	i, n, depth := 0, len(s), 0
	for {
		for i < n && pkgman.Strings_IndexByte(" \t\n;", s[i]) >= 0 {
			i++
		}
		if i >= n {
			return depth == 0
		}
		if s[i] == '}' {
			if depth == 0 {
				return false
			}
			depth--
			i++
			continue
		}
		var ok bool
		if i, ok = sedAddress(s, i, false); !ok {
			return false
		}
		i = skipBlanks(s, i)
		if i < n && s[i] == ',' {
			if i, ok = sedAddress(s, skipBlanks(s, i+1), true); !ok {
				return false
			}
			i = skipBlanks(s, i)
		}
		if i < n && s[i] == '!' {
			i = skipBlanks(s, i+1)
		}
		if i >= n {
			return false
		}
		c := s[i]
		i++
		switch c {
		case '{':
			depth++
			continue
		case 'p', 'P', 'd', 'D', '=', 'n', 'N', 'g', 'G', 'h', 'H', 'x', 'z', 'l', 'q', 'Q':
			for i < n && isDigit(s[i]) {
				i++
			}
		case 's':
			if i, ok = sedSubst(s, i); !ok {
				return false
			}
		case 'y':
			if i, ok = sedParts(s, i, 2); !ok {
				return false
			}
		case 'b', 't', 'T', ':':
			start := i
			for i < n && s[i] != ';' && s[i] != '\n' && s[i] != '}' {
				i++
			}
			if c == ':' && pkgman.Strings_TrimSpace(s[start:i]) == "" {
				return false
			}
		default:
			return false
		}
		i = skipBlanks(s, i)
		if i < n && s[i] != ';' && s[i] != '\n' && s[i] != '}' {
			return false
		}
	}
}

// sedAddress reads an optional address: a line number, first~step, $ or /regex/.
// The second address of a range may also be +N or ~N.
func sedAddress(s string, i int, second bool) (int, bool) {
	n := len(s)
	if i >= n {
		return i, !second
	}
	switch c := s[i]; {
	case isDigit(c):
		for i < n && isDigit(s[i]) {
			i++
		}
		if i < n && s[i] == '~' {
			i++
			for i < n && isDigit(s[i]) {
				i++
			}
		}
	case c == '$':
		i++
	case c == '/':
		var ok bool
		if i, ok = sedDelimited(s, i+1, '/'); !ok {
			return i, false
		}
		for i < n && (s[i] == 'I' || s[i] == 'M') {
			i++
		}
	case second && (c == '+' || c == '~'):
		i++
		if i >= n || !isDigit(s[i]) {
			return i, false
		}
		for i < n && isDigit(s[i]) {
			i++
		}
	default:
		return i, !second
	}
	return i, true
}

// sedSubst reads s/re/text/flags. Only the g p i I m M and number flags are allowed.
func sedSubst(s string, i int) (int, bool) {
	i, ok := sedParts(s, i, 2)
	if !ok {
		return i, false
	}
	for i < len(s) && pkgman.Strings_IndexByte("gpiImM0123456789", s[i]) >= 0 {
		i++
	}
	return i, true
}

// sedParts reads a delimiter and then parts, each ended by that delimiter.
func sedParts(s string, i, parts int) (int, bool) {
	if i >= len(s) || s[i] == '\\' || s[i] == '\n' || s[i] == ' ' {
		return i, false
	}
	d := s[i]
	i++
	for k := 0; k < parts; k++ {
		var ok bool
		if i, ok = sedDelimited(s, i, d); !ok {
			return i, false
		}
	}
	return i, true
}

// sedDelimited moves past text up to an unescaped d.
func sedDelimited(s string, i int, d byte) (int, bool) {
	for i < len(s) {
		switch s[i] {
		case '\\':
			i += 2
			continue
		case d:
			return i + 1, true
		}
		i++
	}
	return i, false
}

func skipBlanks(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

// awkCheck allows awk programs that only read and print. Program files,
// extensions, system(), getline, pipes and print redirects are refused.
func awkCheck(args []string) (string, string) {
	var progs []string
	plain := []string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			plain = append(plain, args[i+1:]...)
			i = len(args)
		case a == "-F" || a == "-v" || a == "--field-separator" || a == "--assign":
			i++
		case pkgman.Strings_HasPrefix(a, "-F") || pkgman.Strings_HasPrefix(a, "-v") ||
			pkgman.Strings_HasPrefix(a, "--field-separator=") || pkgman.Strings_HasPrefix(a, "--assign="):
		case a == "-e" || a == "--source":
			if i+1 >= len(args) {
				return a, ""
			}
			progs = append(progs, args[i+1])
			i++
		case pkgman.Strings_HasPrefix(a, "--source="):
			progs = append(progs, a[len("--source="):])
		case a == "--posix" || a == "--traditional" || a == "--re-interval" ||
			a == "--sandbox" || a == "-S" || a == "--characters-as-bytes" || a == "-b" ||
			a == "--use-lc-numeric" || a == "-N":
		case isFlag(a):
			return a, ""
		default:
			plain = append(plain, a)
		}
	}
	if len(progs) == 0 {
		if len(plain) == 0 {
			return "(missing a program)", ""
		}
		progs = plain[:1]
	}
	for _, p := range progs {
		if bad := awkProgramProblem(p); bad != "" {
			return bad, reasonScript
		}
	}
	return "", ""
}

// awkProgramProblem returns the first unsafe part of an awk program, or "".
func awkProgramProblem(p string) string {
	n := len(p)
	inPrint := false
	depth := 0
	var last byte // last significant character outside strings, for regex detection
	for i := 0; i < n; i++ {
		c := p[i]
		switch {
		case c == '"':
			i++
			for i < n && p[i] != '"' {
				if p[i] == '\\' {
					i++
				}
				i++
			}
			last = '"'
			continue
		case c == '/' && regexCanStart(last):
			i++
			for i < n && p[i] != '/' {
				if p[i] == '\\' {
					i++
				}
				i++
			}
			last = '/'
			continue
		case c == '#':
			for i < n && p[i] != '\n' {
				i++
			}
			continue
		case isNameChar(c) && !isDigit(c):
			start := i
			for i+1 < n && isNameChar(p[i+1]) {
				i++
			}
			switch id := p[start : i+1]; id {
			case "system", "getline":
				return id
			case "print", "printf":
				inPrint = true
			}
		case c == '@':
			return "@"
		case c == '|':
			if i+1 < n && p[i+1] == '|' {
				i++
			} else {
				return "|"
			}
		case c == '>':
			if inPrint && depth == 0 {
				return ">"
			}
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		case c == ';' || c == '\n' || c == '{' || c == '}':
			inPrint = false
		}
		if c != ' ' && c != '\t' {
			last = c
		}
	}
	return ""
}

// regexCanStart reports whether a / after last starts a regex rather than a division.
func regexCanStart(last byte) bool {
	return last == 0 || pkgman.Strings_IndexByte("(,{};!~&|=<>?:+-*%^\n", last) >= 0
}
