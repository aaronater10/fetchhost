package tools

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// Reasons shown to the user when a command is refused.
const (
	reasonNotAllowed = "it is not on the list of allowed read-only commands"
	reasonOption     = "this use of the command can change the host"
	reasonScript     = "this sed or awk script can write files or run commands"
	reasonUnclear    = "this part of the awk script can be read in more than one way, so it cannot be checked"
	reasonRedirect   = "output may only go to /dev/null, stdout or stderr"
	reasonNetwork    = "input from /dev/tcp or /dev/udp opens a network connection"
	reasonSubst      = "running a command inside another command is not allowed"
	reasonVariable   = "shell variables are not allowed"
	reasonSyntax     = "this shell syntax is not allowed"
	reasonName       = "a command must be a plain name or in a standard system folder"
	reasonBrace      = "{ } must be quoted, because some shells expand them into other words"
	reasonLineJoin   = "a backslash at the end of a line is not allowed, because it can hide a command"
	reasonBothOut    = "shells read &> in different ways; use >/dev/null 2>&1"
	reasonAssign     = "only locale and time zone settings may come before a command"
)

// CustomExecDir is the folder on a remote host where its admin may place
// their own scripts. Only custom DB commands may run them, by full path.
// fetchhost cannot see inside them, so they are the user's responsibility.
const CustomExecDir = "/usr/local/libexec/fetchhost"

// DangerCheck allows a command line only when every command in it is a known
// read-only command, used in a read-only way, joined only by ; && || or |.
// It is a safety net, not a security boundary. The error is a
// tools.danger_command AppError with "match" and "reason" args.
func DangerCheck(cmd string) error {
	return dangerError(checkLine(cmd, false))
}

// DangerCheckCustom is DangerCheck for custom DB commands. It also allows
// running any program in CustomExecDir by its full path. The rest of the
// line is checked as usual.
func DangerCheckCustom(cmd string) error {
	return dangerError(checkLine(cmd, true))
}

// CheckRunItem checks a planned command's final text with the check that fits
// where it came from.
func CheckRunItem(r models.RunItem) *models.AppError {
	check := DangerCheck
	if r.Custom {
		check = DangerCheckCustom
	}
	err := check(r.Command)
	if err == nil {
		return nil
	}
	var app *models.AppError
	if pkgman.Errors_As(err, &app) {
		return app
	}
	return models.NewAppError("errman.internal", err)
}

func dangerError(match, reason string) error {
	if match == "" {
		return nil
	}
	return models.NewAppError("tools.danger_command", nil).
		With("match", match).With("reason", reason)
}

// word is one shell word after quote removal.
type word struct {
	text   string
	quoted bool // some part was quoted or escaped
	glob   bool // has an unquoted * ? or [
}

// checkLine returns the first problem in a command line, or "".
func checkLine(s string, custom bool) (match, reason string) {
	segs, match, reason := splitLine(s)
	if match != "" {
		return match, reason
	}
	for _, seg := range segs {
		if match, reason = checkSimple(seg, custom); match != "" {
			return match, reason
		}
	}
	return "", ""
}

// splitLine breaks a line into simple commands. Only ; && || | and newlines
// may join them, and redirects may only point at /dev/null, &1 or &2.
func splitLine(s string) (segs [][]word, match, reason string) {
	var cur []word
	lastSep := ";"
	end := func(sep string) bool {
		if len(cur) == 0 {
			return false
		}
		segs = append(segs, cur)
		cur, lastSep = nil, sep
		return true
	}
	i, n := 0, len(s)
	for i < n {
		c := s[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == ';' || c == '\n':
			if !end(";") {
				return nil, string(c), reasonSyntax
			}
			i++
		case c == '&':
			switch {
			case i+1 < n && s[i+1] == '&':
				if !end("&&") {
					return nil, "&&", reasonSyntax
				}
				i += 2
			case i+1 < n && s[i+1] == '>':
				// bash reads &> as a redirect. Other shells end the command at
				// the & and run what follows as a new one.
				return nil, "&>", reasonBothOut
			default:
				return nil, "&", reasonSyntax
			}
		case c == '|':
			switch {
			case i+1 < n && s[i+1] == '|':
				if !end("||") {
					return nil, "||", reasonSyntax
				}
				i += 2
			case i+1 < n && s[i+1] == '&':
				return nil, "|&", reasonSyntax
			default:
				if !end("|") {
					return nil, "|", reasonSyntax
				}
				i++
			}
		case c == '(' || c == ')':
			return nil, string(c), reasonSyntax
		case c == '>':
			var m string
			if i, m = readRedirect(s, i); m != "" {
				return nil, m, reasonRedirect
			}
		case c == '<':
			if i+1 < n && (s[i+1] == '<' || s[i+1] == '>' || s[i+1] == '&') {
				return nil, s[i : i+2], reasonSyntax
			}
			i++
			for i < n && (s[i] == ' ' || s[i] == '\t') {
				i++
			}
			w, ni, m, r := readWord(s, i)
			if m != "" {
				return nil, m, r
			}
			if w.text == "" {
				return nil, "<", reasonSyntax
			}
			// bash connects to a host when reading these paths.
			if pkgman.Strings_HasPrefix(w.text, "/dev/tcp/") || pkgman.Strings_HasPrefix(w.text, "/dev/udp/") {
				return nil, "< " + w.text, reasonNetwork
			}
			i = ni
		default:
			w, ni, m, r := readWord(s, i)
			if m != "" {
				return nil, m, r
			}
			// A number right before > or < is a file descriptor, not a word.
			if ni < n && (s[ni] == '>' || s[ni] == '<') && !w.quoted && isDigits(w.text) {
				i = ni
				continue
			}
			cur = append(cur, w)
			i = ni
		}
	}
	if len(cur) > 0 {
		segs = append(segs, cur)
	} else if lastSep != ";" {
		return nil, lastSep, reasonSyntax
	}
	if len(segs) == 0 {
		return nil, "(empty)", reasonSyntax
	}
	return segs, "", ""
}

// readRedirect reads an output redirect starting at the ">" at i.
// It returns the operator when the target is not allowed.
func readRedirect(s string, i int) (int, string) {
	op, n := ">", len(s)
	i++
	if i < n && (s[i] == '>' || s[i] == '|') {
		op += string(s[i])
		i++
	}
	if i < n && s[i] == '&' {
		if op == ">" && i+1 < n && (s[i+1] == '1' || s[i+1] == '2') && (i+2 == n || isWordEnd(s[i+2])) {
			return i + 2, ""
		}
		return i, op + "&"
	}
	for i < n && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	w, ni, m, _ := readWord(s, i)
	if m != "" || w.text != "/dev/null" {
		return ni, op
	}
	return ni, ""
}

// readWord reads one word at i the way the shell does, removing quotes.
// It refuses command substitution, variables, comments and unquoted braces.
func readWord(s string, i int) (w word, next int, match, reason string) {
	var b pkgman.Strings_Builder
	n := len(s)
	start := i
	for i < n && !isWordEnd(s[i]) {
		c := s[i]
		switch c {
		case '\\':
			if i+1 >= n {
				return w, i, "\\", reasonSyntax
			}
			if s[i+1] == '\n' {
				return w, i, "\\", reasonLineJoin
			}
			b.WriteByte(s[i+1])
			w.quoted = true
			i += 2
		case '\'':
			j := i + 1
			for j < n && s[j] != '\'' {
				j++
			}
			if j >= n {
				return w, i, "'", reasonSyntax
			}
			b.WriteString(s[i+1 : j])
			w.quoted = true
			i = j + 1
		case '"':
			i++
			for i < n && s[i] != '"' {
				switch s[i] {
				case '\\':
					if i+1 < n && pkgman.Strings_IndexByte("$`\"\\\n", s[i+1]) >= 0 {
						if s[i+1] == '\n' {
							return w, i, "\\", reasonLineJoin
						}
						b.WriteByte(s[i+1])
						i += 2
						continue
					}
				case '`':
					return w, i, "`", reasonSubst
				case '$':
					if m, r := checkDollar(s, i, true); m != "" {
						return w, i, m, r
					}
				}
				b.WriteByte(s[i])
				i++
			}
			if i >= n {
				return w, i, "\"", reasonSyntax
			}
			w.quoted = true
			i++
		case '`':
			return w, i, "`", reasonSubst
		case '$':
			if m, r := checkDollar(s, i, false); m != "" {
				return w, i, m, r
			}
			b.WriteByte(c)
			i++
		case '#':
			if i == start {
				return w, i, "#", reasonSyntax
			}
			b.WriteByte(c)
			i++
		case '{', '}':
			return w, i, string(c), reasonBrace
		case '*', '?', '[':
			w.glob = true
			b.WriteByte(c)
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	w.text = b.String()
	return w, i, "", ""
}

// checkDollar refuses $(...), ${...}, $name and $'...'. A lone $ is text.
func checkDollar(s string, i int, inDouble bool) (string, string) {
	if i+1 >= len(s) {
		return "", ""
	}
	c := s[i+1]
	switch {
	case c == '(':
		return "$(", reasonSubst
	case c == '{':
		return "${", reasonVariable
	case !inDouble && (c == '\'' || c == '"'):
		return "$" + string(c), reasonSyntax
	case isNameChar(c) || pkgman.Strings_IndexByte("@*#?$!-", c) >= 0:
		return "$" + string(c), reasonVariable
	}
	return "", ""
}

// checkSimple checks one simple command: optional locale settings, then an
// allowed command name, then arguments its rule accepts.
func checkSimple(seg []word, custom bool) (string, string) {
	k := 0
	for k < len(seg) && isAssignWord(seg[k].text) {
		if !allowedAssign(seg[k].text) {
			return seg[k].text, reasonAssign
		}
		k++
	}
	if k == len(seg) {
		return seg[0].text, reasonAssign
	}
	cmd := seg[k]
	if custom && isCustomExec(cmd) {
		return "", ""
	}
	name, ok := commandName(cmd)
	if !ok {
		return cmd.text, reasonName
	}
	rule, ok := allowed[name]
	if !ok {
		return cmd.text, reasonNotAllowed
	}
	if rule == nil {
		return "", ""
	}
	args := make([]string, 0, len(seg)-k-1)
	for _, w := range seg[k+1:] {
		args = append(args, w.text)
	}
	if problem, reason := rule(args); problem != "" {
		if reason == "" {
			reason = reasonOption
		}
		return cmd.text + " " + problem, reason
	}
	return "", ""
}

// stdDirs are the folders a command may be named from by full path.
var stdDirs = wordSet("/bin", "/sbin", "/usr/bin", "/usr/sbin", "/usr/local/bin", "/usr/local/sbin")

// commandName returns the plain command name, refusing quoting, wildcards
// and paths outside the standard folders.
func commandName(w word) (string, bool) {
	if w.quoted || w.glob {
		return "", false
	}
	name := w.text
	if slash := pkgman.Strings_LastIndexByte(name, '/'); slash >= 0 {
		if !stdDirs[name[:slash]] {
			return "", false
		}
		name = name[slash+1:]
	}
	if name == "" || !isLowerAlnum(name[0]) {
		return "", false
	}
	for i := 1; i < len(name); i++ {
		if !isLowerAlnum(name[i]) && pkgman.Strings_IndexByte("._+-", name[i]) < 0 {
			return "", false
		}
	}
	return name, true
}

// isCustomExec reports whether w names a program directly inside CustomExecDir.
// Subfolders, quoting and wildcards are refused.
func isCustomExec(w word) bool {
	if w.quoted || w.glob || !pkgman.Strings_HasPrefix(w.text, CustomExecDir+"/") {
		return false
	}
	name := w.text[len(CustomExecDir)+1:]
	if name == "" || name[0] == '.' || pkgman.Strings_IndexByte(name, '/') >= 0 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !isNameChar(c) && c != '.' && c != '-' && c != '+' {
			return false
		}
	}
	return true
}

// isAssignWord reports whether w looks like NAME=value.
func isAssignWord(w string) bool {
	eq := pkgman.Strings_IndexByte(w, '=')
	if eq <= 0 || !(isNameChar(w[0]) && !isDigit(w[0])) {
		return false
	}
	for i := 1; i < eq; i++ {
		if !isNameChar(w[i]) {
			return false
		}
	}
	return true
}

// allowedAssign allows only locale and time zone settings.
func allowedAssign(w string) bool {
	name := w[:pkgman.Strings_IndexByte(w, '=')]
	return name == "LANG" || name == "LANGUAGE" || name == "TZ" || pkgman.Strings_HasPrefix(name, "LC_")
}

func isWordEnd(c byte) bool {
	return pkgman.Strings_IndexByte(" \t\n;&|()<>", c) >= 0
}

func isNameChar(c byte) bool {
	return c == '_' || isDigit(c) || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isLowerAlnum(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'z')
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}

func wordSet(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}
