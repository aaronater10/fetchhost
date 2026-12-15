package tools

import pkgman "fetchhost/pkgs"

// ClassifyOutput decides whether a command's output means it failed.
// Empty output fails, and so does output containing any errMatch entry
// (case-sensitive, first match wins). Trailing whitespace is ignored.
func ClassifyOutput(output string, errMatch []string) (failed bool, reason string) {
	output = pkgman.Strings_TrimRight(output, " \t\r\n\v\f")
	if output == "" {
		return true, "No output or Non-existent"
	}
	for _, m := range errMatch {
		if m != "" && pkgman.Strings_Contains(output, m) {
			return true, "Matched error condition: " + m
		}
	}
	return false, ""
}
