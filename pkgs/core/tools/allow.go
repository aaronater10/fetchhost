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
	"zcat": nil, "bzcat": nil, "xzcat": nil, "zstdcat": nil, "lz4cat": nil,
	"grep": nil, "egrep": nil, "fgrep": nil, "zgrep": nil,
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
	"tree": denyFlags("o"),
	"file": denyFlags("C", "--compile"),

	// System and hardware
	"uname": nil, "arch": nil, "nproc": nil, "getconf": nil, "uptime": nil,
	"cal": nil, "locale": nil, "printenv": nil, "free": nil, "vmstat": nil,
	"iostat": nil, "mpstat": nil, "lscpu": nil, "lsblk": nil, "blkid": nil,
	"findmnt": nil, "lspci": nil, "lsusb": nil, "lsmem": nil, "lsmod": nil,
	"modinfo": nil, "lsns": nil, "lsipc": nil, "lslocks": nil,
	"getenforce": nil, "sestatus": nil, "aa-status": nil, "apparmor_status": nil,
	"lvs": nil, "vgs": nil, "pvs": nil, "lvdisplay": nil, "vgdisplay": nil, "pvdisplay": nil,
	"dmidecode": denyWords("--dump-bin"),
	"lshw":      denyWords("-dump"),
	"sensors":   denyFlags("s", "--set"),
	"date":      denyFlags("s", "--set"),
	"hostname": all(onlyFlags("aAdfiIsyn", "--alias", "--all-fqdns", "--domain",
		"--fqdn", "--long", "--ip-address", "--all-ip-addresses", "--short",
		"--yp", "--nis"), maxArgs(0)),
	"sysctl": all(denyFlags("wpf", "--write", "--load", "--system"), denyEquals),
	"dmesg": denyFlags("CcDEn", "--clear", "--read-clear", "--console-off",
		"--console-on", "--console-level"),
	"journalctl": denyFlags("", "--rotate", "--vacuum-size", "--vacuum-time",
		"--vacuum-files", "--flush", "--sync", "--relinquish-var",
		"--smart-relinquish-var", "--setup-keys", "--update-catalog"),
	"mount":  all(onlyFlags("ltv", "--show-labels", "--types", "--verbose"), maxArgs(0, "-t", "--types")),
	"swapon": all(onlyFlags("s", "--show", "--summary", "--noheadings", "--bytes", "--raw"), maxArgs(0)),
	"smartctl": onlyFlags("aiHAxcljdqgnVP", "--all", "--info", "--health",
		"--attributes", "--xall", "--capabilities", "--log", "--device", "--json",
		"--quietmode", "--scan", "--scan-open", "--get", "--nocheck", "--version", "--presets"),
	"mdadm": all(onlyFlags("DEQVsbvYt", "--detail", "--examine", "--query", "--version",
		"--scan", "--brief", "--verbose", "--detail-platform", "--export", "--test"),
		needFlag("DEQV", "--detail", "--examine", "--query", "--version", "--detail-platform")),
	"zfs": verbSpec{verbs: verbs("list", "get", "userspace", "groupspace",
		"projectspace", "holds", "version"), needVerb: true}.check,
	"zpool": verbSpec{verbs: verbs("list", "status", "get", "iostat", "history",
		"version"), needVerb: true}.check,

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
	"ps": nil, "pgrep": nil, "pidof": nil, "pstree": nil, "lsof": nil, "pmap": nil,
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
	"chronyc": verbSpec{
		noVal:   wordSet("-n", "-c", "-4", "-6", "-a"),
		withVal: wordSet("-h", "-p"),
		verbs: verbs("tracking", "sources", "sourcestats", "activity", "ntpdata",
			"serverstats", "clients", "selectdata", "authdata", "rtcdata"),
		needVerb: true,
	}.check,
	"ntpq": all(onlyFlags("pn46w", "--peers", "--numeric"), needFlag("p", "--peers")),

	// Network
	"ss":      denyFlags("K", "--kill"),
	"netstat": nil, "ping": nil, "ping6": nil, "traceroute": nil, "tracepath": nil,
	"dig": nil, "nslookup": nil, "host": nil,
	"ip": all(denyWords("-b", "-batch", "--batch", "-force"),
		denyWords("add", "del", "delete", "change", "replace", "set", "flush",
			"append", "prepend", "exec", "restore", "attach", "detach")),
	"arp":      denyFlags("dsf", "--delete", "--set", "--file"),
	"route":    all(onlyFlags("nevCFA46", "--numeric", "--extend", "--verbose"), maxArgs(0, "-A")),
	"ifconfig": all(onlyFlags("asv"), maxArgs(1)),
	"iptables": iptablesCheck, "ip6tables": iptablesCheck,
	"iptables-save":  denyFlags("fM", "--file", "--modprobe"),
	"ip6tables-save": denyFlags("fM", "--file", "--modprobe"),
	"nft": verbSpec{
		noVal: wordSet("-a", "--handle", "-n", "--numeric", "-s", "--stateless",
			"-j", "--json", "-N", "-t", "--terse", "-y", "-v", "--version"),
		verbs: verbs("list"),
	}.check,
	"ufw":          verbSpec{noVal: wordSet("--version"), verbs: verbs("status", "show", "version")}.check,
	"firewall-cmd": firewallCheck,
	"resolvectl": verbSpec{
		noVal:   wordSet("--no-pager", "--legend", "-4", "-6"),
		withVal: wordSet("-i", "--interface", "-t", "--type", "-c", "--class", "-p", "--protocol"),
		verbs:   verbs("status", "query", "statistics", "show-cache", "show-server-state"),
	}.check,
	"nmcli": denyWords("modify", "add", "delete", "up", "down", "reload", "connect",
		"disconnect", "set", "on", "off", "import", "export", "clone", "edit", "load",
		"hostname", "logging", "reapply"),
	"openssl": all(verbSpec{verbs: verbs("x509", "version", "verify"), needVerb: true}.check,
		denyWords("-out", "-keyout", "-writerand")),

	// Packages
	"rpm": all(firstFlag("qVK", "--query", "--verify", "--version", "--checksig", "--querytags"),
		denyModes("iUFeE", "--install", "--upgrade", "--freshen", "--erase", "--import",
			"--rebuilddb", "--initdb", "--setperms", "--setugids", "--restore",
			"--eval", "--pipe")),
	"dpkg": onlyFlags("lLsSpCV", "--list", "--listfiles", "--status", "--search",
		"--print-avail", "--print-architecture", "--print-foreign-architectures",
		"--get-selections", "--version", "--audit", "--verify", "--compare-versions"),
	"dpkg-query": nil,
	"apt": all(verbSpec{noVal: wordSet("-q", "-qq"), verbs: verbs("list", "show",
		"policy", "search", "depends", "rdepends", "showsrc"), needVerb: true}.check,
		denyFlags("oc", "--option", "--config-file")),
	"apt-cache": all(verbSpec{noVal: wordSet("-q", "-qq"), verbs: verbs("policy", "show",
		"showpkg", "showsrc", "search", "depends", "rdepends", "madison", "stats",
		"pkgnames", "unmet"), needVerb: true}.check,
		denyFlags("oc", "--option", "--config-file")),
	"dnf": dnfCheck, "yum": dnfCheck,
	"zypper": verbSpec{
		noVal: wordSet("-n", "--non-interactive", "-q", "--quiet", "-x", "--xmlout", "--no-refresh"),
		verbs: verbs("search", "se", "info", "if", "list-updates", "lu", "repos", "lr",
			"packages", "pa", "patterns", "pt", "products", "pd", "patches",
			"list-patches", "lp", "what-provides", "wp", "locks", "ll", "services", "ls"),
		needVerb: true,
	}.check,
	"pacman": all(firstFlag("QVT", "--query", "--version", "--deptest"),
		denyFlags("SRUDFy", "--sync", "--remove", "--upgrade", "--database", "--files", "--refresh")),
	"snap": verbSpec{verbs: verbs("list", "info", "version", "services", "changes",
		"change", "connections", "interfaces", "find", "known", "warnings", "aliases", "logs")}.check,
	"flatpak": verbSpec{verbs: verbs("list", "info", "remotes", "remote-ls", "history", "ps", "search")}.check,
	"pip":     pipCheck, "pip3": pipCheck,

	// Containers
	"docker": dockerCheck, "podman": dockerCheck, "nerdctl": dockerCheck,
	"kubectl": verbSpec{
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
	}.check,
}

// Rules that need more than one helper.

var dnfCheck = all(verbSpec{
	noVal: wordSet("-q", "--quiet", "-C", "--cacheonly"),
	verbs: verbs("list", "info", "search", "repolist", "provides", "whatprovides",
		"check-update", "deplist", "repoquery", "updateinfo"),
	needVerb: true,
}.check, denyFlags("c", "--setopt", "--config", "--installroot"))

var pipCheck = all(verbSpec{
	noVal: wordSet("-q", "--quiet", "--disable-pip-version-check", "--no-color", "-v", "--verbose"),
	verbs: verbs("list", "show", "freeze", "check"),
}.check, denyFlags("", "--log", "--log-file"))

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

// serviceCheck allows "service --status-all" and "service NAME status".
func serviceCheck(args []string) (string, string) {
	if len(args) == 1 && args[0] == "--status-all" {
		return "", ""
	}
	if len(args) == 2 && !isFlag(args[0]) && args[1] == "status" {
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
