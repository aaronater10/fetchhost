package tools

import pkgman "fetchhost/pkgs"

// ShellQuote wraps s in single quotes so a POSIX shell reads it as one plain
// argument and expands nothing in it. A single quote inside s closes the
// quoting, is added escaped, and opens it again.
func ShellQuote(s string) string {
	return "'" + pkgman.Strings_ReplaceAll(s, "'", `'\''`) + "'"
}
