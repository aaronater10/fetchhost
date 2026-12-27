package tools_test

import (
	"testing"

	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

var allowedCmds = []string{
	"uptime",
	"ls -la /etc",
	"/usr/bin/uptime",
	"cat /etc/os-release | grep NAME",
	"uname -a && hostname",
	"df -h || true",
	"uptime; who",
	"uptime ;",
	"LANG=C df -h",
	"LC_ALL=C TZ=UTC date",
	"ls /missing 2>/dev/null",
	"ls /etc >/dev/null 2>&1",
	"ls >> /dev/null",
	"cat < /etc/hostname",
	"grep -r 'a b' /etc",
	"echo '$HOME `id` $(id)'",
	`echo "cost is $"`,
	"find /var/log -name '*.log'",
	"sort -n /etc/group",
	"systemctl status sshd",
	"journalctl -u sshd -n 20",
	"top -b -n 1",
	"crontab -l",
	"lspci -v",
	"ps aux | grep -v grep | wc -l",
}

var blockedCmds = []struct{ cmd, match, reason string }{
	{"", "(empty)", "this shell syntax is not allowed"},
	{"rm -rf /tmp/x", "rm", "it is not on the list of allowed read-only commands"},
	{"ls && rm x", "rm", "it is not on the list of allowed read-only commands"},
	{"ls > out.txt", ">", "output may only go to /dev/null, stdout or stderr"},
	{"ls >> out.txt", ">>", "output may only go to /dev/null, stdout or stderr"},
	{"ls >&3", ">&", "output may only go to /dev/null, stdout or stderr"},
	{"ls &> /dev/null", "&>", "shells read &> in different ways; use >/dev/null 2>&1"},
	{"sleep 1 &", "&", "this shell syntax is not allowed"},
	{"ls |& cat", "|&", "this shell syntax is not allowed"},
	{"(ls)", "(", "this shell syntax is not allowed"},
	{"ls &&", "&&", "this shell syntax is not allowed"},
	{"cat <<EOF", "<<", "this shell syntax is not allowed"},
	{"cat $(whoami)", "$(", "running a command inside another command is not allowed"},
	{"echo `id`", "`", "running a command inside another command is not allowed"},
	{`echo "$(id)"`, "$(", "running a command inside another command is not allowed"},
	{"echo $HOME", "$H", "shell variables are not allowed"},
	{"echo ${HOME}", "${", "shell variables are not allowed"},
	{`echo "$HOME"`, "$H", "shell variables are not allowed"},
	{"echo {a,b}", "{", "{ } must be quoted, because some shells expand them into other words"},
	{"ls \\\nrm x", "\\", "a backslash at the end of a line is not allowed, because it can hide a command"},
	{"FOO=1 ls", "FOO=1", "only locale and time zone settings may come before a command"},
	{"LANG=C", "LANG=C", "only locale and time zone settings may come before a command"},
	{"./script.sh", "./script.sh", "a command must be a plain name or in a standard system folder"},
	{"/tmp/ls", "/tmp/ls", "a command must be a plain name or in a standard system folder"},
	{"'ls' /", "ls", "a command must be a plain name or in a standard system folder"},
	{"l* /", "l*", "a command must be a plain name or in a standard system folder"},
	{"/usr/local/libexec/fetchhost/check-disk", "/usr/local/libexec/fetchhost/check-disk", "a command must be a plain name or in a standard system folder"},
	{"sort -o /tmp/x /etc/group", "sort -o", "this use of the command can change the host"},
	{"find / -delete", "find -delete", "this use of the command can change the host"},
	{"systemctl restart sshd", "", ""},
	{"lspci -Q", "", ""},
	{"top -n 1", "", ""},
	{"crontab -r", "", ""},
	{"sed -i s/a/b/ /etc/hosts", "", ""},
}

// checkBlocked fails unless err is a danger error. An empty match or reason
// is not checked.
func checkBlocked(t *testing.T, err error, match, reason string) {
	t.Helper()
	e := wantID(t, err, "tools.danger_command")
	if match != "" && e.Args["match"] != match {
		t.Errorf("match %q, want %q", e.Args["match"], match)
	}
	if reason != "" && e.Args["reason"] != reason {
		t.Errorf("reason %q, want %q", e.Args["reason"], reason)
	}
	if e.Args["reason"] == "" {
		t.Error("no reason given")
	}
}

func TestDangerCheck(t *testing.T) {
	for _, cmd := range allowedCmds {
		if err := tools.DangerCheck(cmd); err != nil {
			t.Errorf("%q refused: %v", cmd, err)
		}
	}
	for _, c := range blockedCmds {
		t.Run(c.cmd, func(t *testing.T) {
			checkBlocked(t, tools.DangerCheck(c.cmd), c.match, c.reason)
		})
	}
}

func TestDangerCheckCustom(t *testing.T) {
	dir := tools.CustomExecDir
	ok := []string{
		dir + "/check-disk",
		dir + "/check_disk.sh -v /var",
		dir + "/report | grep ERROR",
		"uptime && " + dir + "/report",
	}
	for _, cmd := range ok {
		if err := tools.DangerCheckCustom(cmd); err != nil {
			t.Errorf("%q refused: %v", cmd, err)
		}
	}
	bad := []string{
		dir + "/sub/report",
		dir + "/.hidden",
		dir + "/",
		"'" + dir + "/report'",
		dir + "/re*",
		dir + "/report && rm x",
		dir + "/report > /tmp/out",
		"/usr/local/libexec/other/report",
	}
	for _, cmd := range bad {
		t.Run(cmd, func(t *testing.T) {
			checkBlocked(t, tools.DangerCheckCustom(cmd), "", "")
		})
	}
	// The normal checks still apply to custom lines.
	for _, c := range blockedCmds {
		if c.cmd == dir+"/check-disk" {
			continue
		}
		if err := tools.DangerCheckCustom(c.cmd); err == nil {
			t.Errorf("%q allowed in a custom line", c.cmd)
		}
	}
}

func TestCheckRunItem(t *testing.T) {
	script := tools.CustomExecDir + "/report"
	cases := []struct {
		name    string
		item    models.RunItem
		blocked bool
	}{
		{"managed allowed", models.RunItem{Command: "uptime"}, false},
		{"managed blocked", models.RunItem{Command: "rm -rf /tmp/x"}, true},
		{"managed may not run a custom script", models.RunItem{Command: script}, true},
		{"custom script allowed", models.RunItem{Command: script, Custom: true}, false},
		{"custom blocked", models.RunItem{Command: "reboot", Custom: true}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := tools.CheckRunItem(c.item)
			if !c.blocked {
				if e != nil {
					t.Fatalf("want ok, got %v", e)
				}
				return
			}
			if e == nil || e.ID != "tools.danger_command" {
				t.Fatalf("want tools.danger_command, got %v", e)
			}
		})
	}
}

// Reading from /dev/tcp or /dev/udp makes bash open a network connection.
func TestDangerNetworkInput(t *testing.T) {
	blocked := []string{
		"cat < /dev/tcp/example.com/80",
		"cat </dev/tcp/example.com/80",
		"cat 0</dev/tcp/example.com/80",
		"cat < /dev/udp/example.com/53",
		`cat < "/dev/tcp/example.com/80"`,
		"cat < '/dev/udp/example.com/53'",
		`cat < /dev/\tcp/example.com/80`,
		"head -n 1 < /dev/tcp/example.com/80 | wc -l",
		"exec 3<>/dev/tcp/example.com/80",
	}
	for _, cmd := range blocked {
		t.Run(cmd, func(t *testing.T) {
			checkBlocked(t, tools.DangerCheck(cmd), "", "")
			checkBlocked(t, tools.DangerCheckCustom(cmd), "", "")
		})
	}
	checkBlocked(t, tools.DangerCheck("cat < /dev/tcp/example.com/80"), "< /dev/tcp/example.com/80",
		"input from /dev/tcp or /dev/udp opens a network connection")

	allowed := []string{
		"cat < /dev/null",
		"cat < somefile.txt",
		"wc -l < /etc/hostname",
		"cat /dev/tcp-notes.txt",
		"cat < /dev/tcpfile",
	}
	for _, cmd := range allowed {
		if err := tools.DangerCheck(cmd); err != nil {
			t.Errorf("%q refused: %v", cmd, err)
		}
	}
}
