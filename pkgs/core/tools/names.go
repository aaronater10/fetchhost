package tools

import pkgman "fetchhost/pkgs"

// TitleCase makes the first letter of each word uppercase and the rest
// lowercase: "custom_tools" gives "Custom_Tools".
func TitleCase(s string) string {
	b := []byte(pkgman.Strings_ToLower(s))
	start := true
	for i, c := range b {
		isLetter := c >= 'a' && c <= 'z'
		if isLetter && start {
			b[i] = c - 'a' + 'A'
		}
		start = !isLetter
	}
	return string(b)
}
