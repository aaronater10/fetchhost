package argman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

const maxPort = 65535

// ParseTargets reads a comma-separated list of [account@]host[=option][:port]
// entries, in order. Blank entries are dropped, so the result may be empty.
// More than max targets is an error.
func ParseTargets(arg string, max int) ([]models.Target, *models.AppError) {
	var targets []models.Target
	for _, entry := range pkgman.Strings_Split(arg, ",") {
		entry = pkgman.Strings_TrimSpace(entry)
		if entry == "" {
			continue
		}
		t, option, hasOption, err := parseEntry(entry)
		if err != nil {
			return nil, err
		}
		hosts := []string{t.Host}
		if hasOption {
			if hosts, err = expandOption(entry, t.Host, option, max-len(targets), max); err != nil {
				return nil, err
			}
		}
		if len(targets)+len(hosts) > max {
			return nil, tooManyTargets(max)
		}
		for _, host := range hosts {
			t.Index, t.Host = len(targets), host
			targets = append(targets, t)
		}
	}
	return targets, nil
}

// parseEntry splits one entry. With an option, Host is the part before the "=".
func parseEntry(entry string) (t models.Target, option string, hasOption bool, err *models.AppError) {
	t.Raw = entry
	bad := targetError("argman.target_syntax", entry)

	rest := entry
	if at := pkgman.Strings_IndexByte(rest, '@'); at >= 0 {
		t.Account, rest = rest[:at], rest[at+1:]
		if t.Account == "" || pkgman.Strings_Contains(rest, "@") {
			return t, "", false, bad
		}
	}

	if pkgman.Strings_HasPrefix(rest, "[") {
		end := pkgman.Strings_IndexByte(rest, ']')
		if end < 0 {
			return t, "", false, bad
		}
		var ok bool
		if t.Host, ok = parseIPv6(rest[1:end]); !ok {
			return t, "", false, bad
		}
		if rest = rest[end+1:]; rest == "" {
			return t, "", false, nil
		}
		if rest[0] != ':' {
			return t, "", false, bad
		}
		if t.Port, ok = parsePort(rest[1:]); !ok {
			return t, "", false, bad
		}
		return t, "", false, nil
	}

	if colon := pkgman.Strings_IndexByte(rest, ':'); colon >= 0 {
		var ok bool
		if t.Port, ok = parsePort(rest[colon+1:]); !ok {
			return t, "", false, bad
		}
		rest = rest[:colon]
	}
	if eq := pkgman.Strings_IndexByte(rest, '='); eq >= 0 {
		rest, option, hasOption = rest[:eq], rest[eq+1:], true
	}
	if !isHost(rest) {
		return t, "", false, bad
	}
	t.Host = pkgman.Strings_ToLower(rest)
	return t, option, hasOption, nil
}

// expandOption makes the hosts for prefix=option: "3" gives 1 to 3 and "2-5"
// gives 2 to 5. A leading zero in the first number sets the width, so "05"
// gives 01 to 05. No more than room hosts are made.
func expandOption(entry, prefix, option string, room, max int) ([]string, *models.AppError) {
	if pkgman.Strings_Contains(option, "=") {
		return nil, targetError("argman.opt_dup_specifier", entry)
	}

	first, last, isRange := option, option, false
	if dash := pkgman.Strings_IndexByte(option, '-'); dash >= 0 {
		first, last, isRange = option[:dash], option[dash+1:], true
	}
	if !isDigits(first) || !isDigits(last) {
		if isRange {
			return nil, targetError("argman.opt_range_values", entry)
		}
		return nil, targetError("argman.opt_bad", entry)
	}
	// Numbers too big for an int are far above any limit.
	from, err1 := pkgman.Strconv_Atoi(first)
	to, err2 := pkgman.Strconv_Atoi(last)
	if err1 != nil || err2 != nil {
		return nil, tooManyTargets(max)
	}

	if !isRange {
		from = 1
		if to == 0 {
			to = 1
		}
	}
	if from > to {
		return nil, targetError("argman.opt_range_order", entry)
	}
	if to-from >= room {
		return nil, tooManyTargets(max)
	}

	width := 0
	if first[0] == '0' {
		width = len(first)
	}
	hosts := make([]string, 0, to-from+1)
	for n := from; ; n++ {
		hosts = append(hosts, pkgman.Fmt_Sprintf("%s%0*d", prefix, width, n))
		if n == to {
			return hosts, nil
		}
	}
}

// parsePort reads a port from 1 to 65535.
func parsePort(s string) (int, bool) {
	if !isDigits(s) {
		return 0, false
	}
	n, err := pkgman.Strconv_Atoi(s)
	return n, err == nil && n >= 1 && n <= maxPort
}

// parseIPv6 checks the address inside [ ]. A zone such as %eth0 is kept as typed.
func parseIPv6(s string) (string, bool) {
	addr, zone := s, ""
	if pct := pkgman.Strings_IndexByte(s, '%'); pct >= 0 {
		addr, zone = s[:pct], s[pct:]
		if !isHost(zone[1:]) {
			return "", false
		}
	}
	if !pkgman.Strings_Contains(addr, ":") || pkgman.Net_ParseIP(addr) == nil {
		return "", false
	}
	return pkgman.Strings_ToLower(addr) + zone, true
}

// isHost allows letters, digits, "_", "." and "-", not starting with "." or "-".
func isHost(s string) bool {
	if s == "" || s[0] == '.' || s[0] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z') && !isUpper(c) && !(c >= '0' && c <= '9') && c != '_' && c != '.' && c != '-' {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

func targetError(id, entry string) *models.AppError {
	return models.NewAppError(id, nil).With("target", entry)
}

func tooManyTargets(max int) *models.AppError {
	return models.NewAppError("argman.too_many_targets", nil).With("max", pkgman.Strconv_Itoa(max))
}
