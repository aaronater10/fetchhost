package tools

// allowed lists every command a DB may run. A nil rule means every use of
// the command only reads. Anything not listed is refused. Compiled in on
// purpose so no config can loosen it.
var allowed = map[string]check{
	// Reading and filtering text
	"cat": nil, "tac": nil, "head": nil, "tail": nil, "nl": nil, "wc": nil,
	"cut": nil, "tr": nil, "column": nil, "fold": nil, "fmt": nil, "expand": nil,
	"unexpand": nil, "rev": nil, "paste": nil, "join": nil, "comm": nil,
	"cmp": nil, "diff": nil, "echo": nil, "printf": nil, "seq": nil, "expr": nil,
	"true": nil, "false": nil, "strings": nil, "od": nil, "hexdump": nil,
	"zcat": nil, "bzcat": nil, "xzcat": nil,
	"zstdcat": onlyFlags("dcfqv", "--decompress", "--stdout", "--force", "--quiet", "--verbose", "--long"),
	"lz4cat":  all(onlyFlags("dcfqv", "--decompress", "--stdout", "--force", "--quiet", "--verbose"), maxArgs(1)),
	"grep":    nil, "egrep": nil, "fgrep": nil, "zgrep": nil,
	"sort": denyFlags("o", "--output", "--compress-program"),
	"uniq": maxArgs(1, "-f", "-s", "-w", "--skip-fields", "--skip-chars", "--check-chars"),
	"sed":  sedCheck,
	"awk":  awkCheck, "gawk": awkCheck, "mawk": awkCheck, "nawk": awkCheck,

	// Files and folders
	"ls": nil, "stat": nil, "du": nil, "df": nil, "readlink": nil, "realpath": nil,
	"basename": nil, "dirname": nil, "which": nil, "whereis": nil, "locate": nil,
	"lsattr": nil, "getfacl": nil, "getfattr": nil, "namei": nil,
	"md5sum": nil, "sha1sum": nil, "sha224sum": nil, "sha256sum": nil,
	"sha384sum": nil, "sha512sum": nil, "b2sum": nil, "cksum": nil, "sum": nil,
	"find": denyWords("-delete", "-exec", "-execdir", "-ok", "-okdir",
		"-fprint", "-fprint0", "-fprintf", "-fls"),
	"tree": denyFlags("oR"),
	"file": denyFlags("C", "--compile"),

	// System and hardware
	"uname": nil, "arch": nil, "nproc": nil, "getconf": nil, "uptime": nil,
	"cal": nil, "locale": nil, "printenv": nil, "free": nil, "vmstat": nil,
	"iostat": nil, "mpstat": nil, "lscpu": nil, "lsblk": nil,
	"findmnt": nil, "lsusb": nil, "lsmem": nil, "lsmod": nil,
	"modinfo": nil, "lsns": nil, "lsipc": nil, "lslocks": nil,
	"getenforce": nil, "sestatus": nil, "aa-status": nil, "apparmor_status": nil,
	"lvs": lvmCheck, "vgs": lvmCheck, "pvs": lvmCheck,
	"lvdisplay": lvmCheck, "vgdisplay": lvmCheck, "pvdisplay": lvmCheck,
	// lspci -q and -Q save a cache file, and -O can choose where.
	"lspci":     denyFlags("qQOAH"),
	"blkid":     denyFlags("cgw", "--cache-file", "--garbage-collect"),
	"dmidecode": denyPrefixes("--dump-"),
	"lshw":      denyWords("-dump"),
	"sensors":   denyFlags("s", "--set"),
	"date":      dateCheck,
	"hostname": all(onlyFlags("aAdfiIsyn", "--alias", "--all-fqdns", "--domain",
		"--fqdn", "--long", "--ip-address", "--all-ip-addresses", "--short",
		"--yp", "--nis"), maxArgs(0)),
	"sysctl": all(denyFlags("wpf", "--write", "--load", "--system"), denyEquals),
	"dmesg": denyFlags("CcDEn", "--clear", "--read-clear", "--console-off",
		"--console-on", "--console-level"),
	"journalctl": all(denyFlags("", "--rotate", "--vacuum-size", "--vacuum-time",
		"--vacuum-files", "--flush", "--sync", "--relinquish-var",
		"--smart-relinquish-var", "--setup-keys", "--update-catalog"),
		denyPrefixes("--cursor-")),
	"mount":  all(onlyFlags("ltv", "--show-labels", "--types", "--verbose"), maxArgs(0, "-t", "--types")),
	"swapon": all(onlyFlags("s", "--show", "--summary", "--noheadings", "--bytes", "--raw"), maxArgs(0)),
	"smartctl": all(onlyFlags("aiHAxcljdqgnVP", "--all", "--info", "--health",
		"--attributes", "--xall", "--capabilities", "--log", "--device", "--json",
		"--quietmode", "--scan", "--scan-open", "--get", "--nocheck", "--version", "--presets"),
		denyText("scterc,", "scttempint,", ",reset")),
	"mdadm": all(onlyFlags("DEQVsbvYt", "--detail", "--examine", "--query", "--version",
		"--scan", "--brief", "--verbose", "--detail-platform", "--export", "--test"),
		needFlag("DEQV", "--detail", "--examine", "--query", "--version", "--detail-platform")),
	"zfs": verbSpec{verbs: verbs("list", "get", "userspace", "groupspace",
		"projectspace", "holds", "version"), needVerb: true}.check,
	"zpool": all(verbSpec{verbs: verbs("list", "status", "get", "iostat", "history",
		"version"), needVerb: true}.check, denyFlags("c")),

	// Users and sessions
	"whoami": nil, "id": nil, "groups": nil, "who": nil, "w": nil, "users": nil,
	"logname": nil, "last": nil, "lastb": nil, "getent": nil,
	"crontab": all(onlyFlags("lu"), needFlag("l"), maxArgs(0, "-u")),
	"lastlog": denyFlags("CS", "--clear", "--set"),
	"faillog": denyFlags("rlm", "--reset", "--lock-secs", "--maximum"),
	"chage":   all(onlyFlags("li", "--list", "--iso8601"), needFlag("l", "--list")),
	"passwd":  all(onlyFlags("Sa", "--status", "--all"), needFlag("S", "--status")),
	"env":     all(onlyFlags("0", "--null"), maxArgs(0)),

	// Processes
	"ps": nil, "pgrep": nil, "pidof": nil, "pstree": nil, "lsof": nil,
	"pmap":  denyFlags("nN", "--create-rc", "--create-rc-to"),
	"top":   needFlag("b", "--batch"),
	"sar":   denyFlags("o"),
	"fuser": denyFlags("kK", "--kill"),

	// Services and time
	"systemctl": verbSpec{
		noVal: wordSet("--no-pager", "--full", "-l", "--all", "-a", "--user", "--system",
			"--plain", "--no-legend", "-q", "--quiet", "--failed", "--version"),
		withVal: wordSet("-t", "--type", "--state", "-p", "--property", "-n", "--lines", "-o", "--output"),
		verbs: verbs("status", "show", "cat", "list-units", "list-unit-files",
			"list-sockets", "list-timers", "list-jobs", "list-dependencies",
			"is-active", "is-enabled", "is-failed", "is-system-running",
			"get-default", "show-environment"),
	}.check,
	"service": serviceCheck,
	"hostnamectl": verbSpec{
		noVal: wordSet("--static", "--transient", "--pretty", "--no-ask-password"),
		verbs: verbs("status"),
	}.check,
	"timedatectl": verbSpec{
		noVal:   wordSet("--no-pager", "-a", "--all", "--value"),
		withVal: wordSet("-p", "--property"),
		verbs:   verbs("status", "show", "list-timezones", "timesync-status", "show-timesync"),
	}.check,
	"localectl": verbSpec{
		noVal: wordSet("--no-pager"),
		verbs: verbs("status", "list-locales", "list-keymaps", "list-x11-keymap-models",
			"list-x11-keymap-layouts", "list-x11-keymap-variants", "list-x11-keymap-options"),
	}.check,
	"chronyc": all(verbSpec{
		noVal:   wordSet("-n", "-c", "-4", "-6", "-a"),
		withVal: wordSet("-h", "-p"),
		verbs: verbs("tracking", "sources", "sourcestats", "activity", "ntpdata",
			"serverstats", "clients", "selectdata", "authdata", "rtcdata"),
		needVerb: true,
	}.check, denyWords("-r"), denyText(" ", "\t", "\n")),
	"ntpq": all(onlyFlags("pn46w", "--peers", "--numeric"), needFlag("p", "--peers")),

	// Network
	"ss":      denyFlags("KD", "--kill", "--diag"),
	"netstat": nil, "ping": nil, "ping6": nil, "traceroute": nil, "tracepath": nil,
	"dig": nil, "nslookup": nil, "host": nil,
	"ip":       ipCheck,
	"arp":      denyFlags("dsf", "--delete", "--set", "--file"),
	"route":    all(onlyFlags("nevCFA46", "--numeric", "--extend", "--verbose"), maxArgs(0, "-A")),
	"ifconfig": all(onlyFlags("asv"), maxArgs(1)),
	"iptables": iptablesCheck, "ip6tables": iptablesCheck,
	"iptables-save":  denyFlags("fM", "--file", "--modprobe"),
	"ip6tables-save": denyFlags("fM", "--file", "--modprobe"),
	// nft joins its arguments and splits them again at ; so it must be refused even quoted.
	"nft": all(verbSpec{
		noVal: wordSet("-a", "--handle", "-n", "--numeric", "-s", "--stateless",
			"-j", "--json", "-N", "-t", "--terse", "-y", "-v", "--version"),
		verbs: verbs("list"),
	}.check, onlyFlags("ansjNtyv", "--handle", "--numeric", "--stateless", "--json", "--terse", "--version"),
		denyText(";", "\n", "{", "}")),
	"ufw":          verbSpec{noVal: wordSet("--version"), verbs: verbs("status", "show", "version")}.check,
	"firewall-cmd": firewallCheck,
	"resolvectl": verbSpec{
		noVal:   wordSet("--no-pager", "--legend", "-4", "-6"),
		withVal: wordSet("-i", "--interface", "-t", "--type", "-c", "--class", "-p", "--protocol"),
		verbs:   verbs("status", "query", "statistics", "show-cache", "show-server-state"),
	}.check,
	"nmcli":   nmcliCheck,
	"openssl": opensslCheck,

	// Packages
	"rpm": all(firstFlag("qVK", "--query", "--verify", "--version", "--checksig", "--querytags"),
		denyModes("iUFeE"), denyText("%(", "%{lua:"),
		onlyFlags("qVKafgplisdcRPvLA", "--query", "--verify", "--version", "--checksig",
			"--querytags", "--all", "--file", "--group", "--package", "--whatprovides",
			"--whatrequires", "--whatconflicts", "--whatobsoletes", "--whatrecommends",
			"--whatsuggests", "--list", "--info", "--state", "--docfiles", "--configfiles",
			"--licensefiles", "--dump", "--last", "--changelog", "--changes", "--scripts",
			"--triggers", "--triggerscripts", "--filetriggers", "--provides", "--requires",
			"--conflicts", "--obsoletes", "--recommends", "--suggests", "--supplements",
			"--enhances", "--filesbypkg", "--filecaps", "--fileclass", "--queryformat", "--qf",
			"--xml", "--json", "--quiet", "--verbose", "--nodigest", "--nosignature", "--nodeps",
			"--nofiles", "--noscripts", "--nofiledigest", "--nosize", "--nomtime", "--nomode",
			"--nouser", "--nogroup", "--nolinkto", "--nordev", "--nocaps")),
	"dpkg": onlyFlags("lLsSpCV", "--list", "--listfiles", "--status", "--search",
		"--print-avail", "--print-architecture", "--print-foreign-architectures",
		"--get-selections", "--version", "--audit", "--verify", "--compare-versions"),
	"dpkg-query": nil,
	"apt": all(verbSpec{noVal: wordSet("-q", "-qq"), verbs: verbs("list", "show",
		"policy", "search", "depends", "rdepends", "showsrc"), needVerb: true}.check, aptFlags),
	"apt-cache": all(verbSpec{noVal: wordSet("-q", "-qq"), verbs: verbs("policy", "show",
		"showpkg", "showsrc", "search", "depends", "rdepends", "madison", "stats",
		"pkgnames", "unmet"), needVerb: true}.check, aptFlags),
	"dnf": dnfCheck, "yum": dnfCheck,
	"zypper": all(verbSpec{
		noVal: wordSet("-n", "--non-interactive", "-q", "--quiet", "-x", "--xmlout", "--no-refresh"),
		verbs: verbs("search", "se", "info", "if", "list-updates", "lu", "repos", "lr",
			"packages", "pa", "patterns", "pt", "products", "pd", "patches",
			"list-patches", "lp", "what-provides", "wp", "locks", "ll", "services", "ls"),
		needVerb: true,
	}.check, denyFlags("e", "--export")),
	"pacman": all(firstFlag("QVT", "--query", "--version", "--deptest"),
		denyFlags("SRUDFy", "--sync", "--remove", "--upgrade", "--database", "--files", "--refresh")),
	"snap": verbSpec{verbs: verbs("list", "info", "version", "services", "changes",
		"change", "connections", "interfaces", "find", "known", "warnings", "aliases", "logs")}.check,
	"flatpak": verbSpec{verbs: verbs("list", "info", "remotes", "remote-ls", "history", "ps", "search")}.check,
	"pip":     pipCheck, "pip3": pipCheck,

	// Containers
	"docker": dockerCheck, "podman": dockerCheck, "nerdctl": dockerCheck,
	"kubectl": all(verbSpec{
		noVal: wordSet("--insecure-skip-tls-verify"),
		withVal: wordSet("-n", "--namespace", "--context", "--cluster", "--user",
			"--kubeconfig", "-s", "--server", "--request-timeout", "-v"),
		verbs: map[string]map[string]bool{
			"get": nil, "describe": nil, "logs": nil, "top": nil, "version": nil,
			"cluster-info": nil, "api-resources": nil, "api-versions": nil,
			"explain": nil, "events": nil,
			"auth":   sub("can-i", "whoami"),
			"config": sub("view", "get-contexts", "current-context", "get-clusters", "get-users"),
		},
		needVerb: true,
	}.check, denyPrefixes("--output-d", "--profile", "--cache-dir", "--log-dir", "--log-file")),
}

// Rules that need more than one helper.

var dnfCheck = all(verbSpec{
	noVal: wordSet("-q", "--quiet", "-C", "--cacheonly"),
	verbs: verbs("list", "info", "search", "repolist", "provides", "whatprovides",
		"check-update", "deplist", "repoquery", "updateinfo"),
	needVerb: true,
}.check, denyFlags("c", "--setopt", "--config", "--installroot", "--debugsolver"))

var pipCheck = all(verbSpec{
	noVal: wordSet("-q", "--quiet", "--disable-pip-version-check", "--no-color", "-v", "--verbose"),
	verbs: verbs("list", "show", "freeze", "check"),
}.check, denyFlags("", "--log", "--log-file", "--python"), denyPrefixes("--local-"))

var dockerCheck = verbSpec{
	noVal:   wordSet("-v", "--version", "-D", "--debug"),
	withVal: wordSet("-H", "--host", "-c", "--context", "--config", "-l", "--log-level"),
	verbs: map[string]map[string]bool{
		"ps": nil, "images": nil, "inspect": nil, "logs": nil, "top": nil, "port": nil,
		"stats": nil, "version": nil, "info": nil, "diff": nil, "history": nil, "events": nil,
		"container": sub("ls", "list", "ps", "inspect", "logs", "top", "port", "stats", "diff"),
		"image":     sub("ls", "list", "inspect", "history"),
		"network":   sub("ls", "list", "inspect"),
		"volume":    sub("ls", "list", "inspect"),
		"system":    sub("df", "info"),
		"compose":   sub("ps", "ls", "images", "top", "logs", "version", "port"),
		"node":      sub("ls", "inspect", "ps"),
		"service":   sub("ls", "inspect", "ps", "logs"),
		"stack":     sub("ls", "ps", "services"),
		"context":   sub("ls", "list", "inspect", "show"),
		"plugin":    sub("ls", "inspect"),
	},
	subWithVal: wordSet("-f", "--file", "-p", "--project-name", "--project-directory",
		"--env-file", "--profile"),
}.check

// iptables may only list rules.
var iptablesCheck = all(onlyFlags("LSnvxtw", "--list", "--list-rules", "--numeric",
	"--verbose", "--exact", "--line-numbers", "--table", "--wait"),
	needFlag("LS", "--list", "--list-rules"))

// lvmCheck refuses --config, which can send LVM's log to any file.
var lvmCheck = denyFlags("", "--config")

// aptFlags allows only display options; -o and -c could change any apt setting.
var aptFlags = onlyFlags("qanfi", "--quiet", "--all-versions", "--no-all-versions",
	"--names-only", "--full", "--installed", "--upgradable", "--upgradeable",
	"--manual-installed", "--recurse", "--important", "--no-recommends", "--no-suggests",
	"--no-conflicts", "--no-breaks", "--no-replaces", "--no-enhances")

// words builds one tree level where every word allows the same things after it.
func words(after wordTree, names ...string) wordTree {
	t := make(wordTree, len(names))
	for _, n := range names {
		t[n] = after
	}
	return t
}

// merge joins tree levels into one.
func merge(levels ...wordTree) wordTree {
	t := wordTree{}
	for _, l := range levels {
		for k, v := range l {
			t[k] = v
		}
	}
	return t
}

// ipShow are the words ip takes as "show" for every object. A lone "s" is only
// added where ip reads it as show: "ip link s" means "ip link set".
var ipShow = words(nil, "show", "sh", "list", "lst", "ls")

var ipCheck = treeCheck(
	wordSet("-4", "-6", "-0", "-a", "-all", "-B", "-br", "-brief", "-c", "-color", "-d",
		"-details", "-h", "-human", "-human-readable", "-iec", "-j", "-json", "-N", "-Numeric",
		"-o", "-oneline", "-p", "-pretty", "-r", "-resolve", "-s", "-stats", "-statistics",
		"-t", "-timestamp", "-ts", "-tshort", "-V", "-Version", "--brief", "--color",
		"--details", "--json", "--oneline", "--pretty", "--stats", "--statistics"),
	wordSet("-f", "-family", "-n", "-netns", "-l", "-loops", "-rc", "-rcvbuf"),
	merge(
		words(merge(ipShow, words(nil, "s")), "a", "addr", "address"),
		words(merge(ipShow, words(nil, "s", "get")), "r", "ro", "route"),
		words(merge(ipShow, words(nil, "xstats", "afstats")), "l", "link"),
		words(merge(ipShow, words(nil, "get")), "n", "ne", "neigh", "neighbor", "neighbour",
			"nexthop", "tcp_metrics", "tcpmetrics"),
		words(merge(ipShow, words(nil, "identify", "pids", "list-id")), "netns", "vrf"),
		words(ipShow, "ru", "rule", "maddr", "maddress", "mroute", "mrule", "ntable", "netconf",
			"tunnel", "tuntap", "addrlabel", "token", "macsec", "l2tp", "fou", "stats"),
		words(words(ipShow, "endpoint", "limits"), "mptcp"),
		words(words(merge(ipShow, words(nil, "get", "count")), "state", "policy"), "xfrm"),
		words(nil, "monitor", "help"),
	))

var nmcliCheck = treeCheck(
	wordSet("-t", "--terse", "-p", "--pretty", "-s", "--show-secrets", "-o", "--overview",
		"-v", "--version"),
	wordSet("-c", "--colors", "-f", "--fields", "-g", "--get-values", "-e", "--escape",
		"-m", "--mode", "-w", "--wait"),
	merge(
		words(words(nil, "status", "permissions"), "g", "gen", "general"),
		words(words(nil, "connectivity"), "n", "net", "networking"),
		words(words(wordTree{}, "all", "wifi", "wwan"), "r", "radio"),
		words(words(nil, "show"), "c", "con", "conn", "connection"),
		words(merge(words(nil, "status", "show"), words(words(nil, "list"), "wifi", "lldp")),
			"d", "dev", "device"),
		words(nil, "monitor", "help"),
	))

// dateCheck allows date to print the time. A plain argument must be a +FORMAT,
// because anything else sets the clock.
func dateCheck(args []string) (string, string) {
	long := wordSet("--utc", "--universal", "--rfc-email", "--rfc-3339", "--iso-8601",
		"--debug", "--resolution", "--help", "--version")
	withVal := wordSet("--date", "--file", "--reference")
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--" || (a != "" && a[0] == '+'):
		case isShort(a):
			for j := 1; j < len(a); j++ {
				if a[j] == 'u' || a[j] == 'R' {
					continue
				}
				if a[j] == 'I' {
					break // the rest is its optional value
				}
				if !containsByte("dfr", a[j]) {
					return a, ""
				}
				if j == len(a)-1 {
					i++ // the value is the next argument
				}
				break
			}
		case isFlag(a) && withVal[flagName(a)]:
			if flagName(a) == a {
				i++
			}
		case isFlag(a) && long[flagName(a)]:
		default:
			return a, ""
		}
	}
	return "", ""
}

// opensslCheck allows only listed read options. openssl takes -out, --out and
// --out=FILE as the same option, so all are compared as "out".
func opensslCheck(args []string) (string, string) {
	if len(args) == 0 {
		return "(missing a subcommand)", ""
	}
	flags, ok := opensslFlags[args[0]]
	if !ok {
		return args[0], ""
	}
	for _, a := range args[1:] {
		if !isFlag(a) {
			continue
		}
		name := flagName(a)[1:]
		if len(name) > 1 && name[0] == '-' {
			name = name[1:]
		}
		if !flags[name] {
			return args[0] + " " + a, ""
		}
	}
	return "", ""
}

var opensslFlags = map[string]map[string]bool{
	"version": wordSet("a", "v", "b", "o", "f", "p", "d", "e", "m", "r", "c"),
	"x509": wordSet("in", "inform", "outform", "noout", "text", "dates", "startdate", "enddate",
		"subject", "issuer", "serial", "hash", "subject_hash", "issuer_hash", "fingerprint",
		"purpose", "email", "ocsp_uri", "ocspid", "modulus", "pubkey", "ext", "nameopt",
		"certopt", "checkend", "checkhost", "checkemail", "checkip", "alias", "md5", "sha1",
		"sha256", "sha384", "sha512"),
	"verify": wordSet("CAfile", "CApath", "no-CAfile", "no-CApath", "untrusted", "trusted",
		"CRLfile", "crl_check", "crl_check_all", "partial_chain", "purpose", "show_chain",
		"verbose", "nameopt", "verify_hostname", "verify_email", "verify_ip", "x509_strict",
		"issuer_checks", "attime", "check_ss_sig"),
}

// serviceCheck allows "service --status-all" and "service NAME status".
// The name may not hold a / because service would run the file it points to.
func serviceCheck(args []string) (string, string) {
	if len(args) == 1 && args[0] == "--status-all" {
		return "", ""
	}
	if len(args) == 2 && !isFlag(args[0]) && !containsByte(args[0], '/') && args[1] == "status" {
		return "", ""
	}
	if len(args) >= 2 {
		return args[1], ""
	}
	return "(only status is allowed)", ""
}

// firewallCheck allows only firewall-cmd's list, get, query and info options.
func firewallCheck(args []string) (string, string) {
	read := []string{"--list-", "--get-", "--query-", "--info-", "--zone="}
	for _, a := range args {
		switch a {
		case "--state", "--version", "--permanent", "-q", "--quiet", "-V":
			continue
		}
		ok := false
		for _, p := range read {
			if len(a) > len(p) && a[:len(p)] == p {
				ok = true
				break
			}
		}
		if !ok {
			return a, ""
		}
	}
	return "", ""
}

// denyEquals refuses NAME=value arguments (sysctl uses them to set values).
func denyEquals(args []string) (string, string) {
	for _, a := range args {
		if !isFlag(a) && len(a) > 0 && containsByte(a, '=') {
			return a, ""
		}
	}
	return "", ""
}

// firstFlag requires the first argument to pick a read mode: a short option
// group starting with one of the letters, or one of the long options.
func firstFlag(letters string, long ...string) check {
	longSet := wordSet(long...)
	return func(args []string) (string, string) {
		if len(args) == 0 {
			return "(missing a read-only option)", ""
		}
		a := args[0]
		if isShort(a) && containsByte(letters, a[1]) {
			return "", ""
		}
		if isFlag(a) && longSet[flagName(a)] {
			return "", ""
		}
		return a, ""
	}
}

// denyModes refuses short option groups that start with one of the letters
// (rpm picks its mode by the first letter: -qi reads, -i installs), and the long options.
func denyModes(letters string, long ...string) check {
	longSet := wordSet(long...)
	return func(args []string) (string, string) {
		for _, a := range options(args) {
			if isShort(a) && containsByte(letters, a[1]) {
				return a, ""
			}
			if isFlag(a) && !isShort(a) && longSet[flagName(a)] {
				return a, ""
			}
		}
		return "", ""
	}
}

func containsByte(s string, c byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return true
		}
	}
	return false
}
