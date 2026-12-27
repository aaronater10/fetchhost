package tools_test

import (
	"testing"

	"fetchhost/pkgs/core/tools"
)

const (
	whyScript  = "this sed or awk script can write files or run commands"
	whyUnclear = "this part of the awk script can be read in more than one way, so it cannot be checked"
	whyOption  = "this use of the command can change the host"
)

// scriptCase is a refused line, with the reason to expect ("" is not checked).
type scriptCase struct{ cmd, reason string }

func runScripts(t *testing.T, allowed []string, refused []scriptCase) {
	t.Helper()
	for _, cmd := range allowed {
		if err := tools.DangerCheck(cmd); err != nil {
			t.Errorf("%q refused: %v", cmd, err)
		}
	}
	for _, c := range refused {
		t.Run(c.cmd, func(t *testing.T) {
			checkBlocked(t, tools.DangerCheck(c.cmd), "", c.reason)
		})
	}
}

func TestSedScripts(t *testing.T) {
	allowed := []string{
		"sed -n '1,5p' /etc/hosts",
		"sed 's/a/b/g' /etc/hosts",
		"sed 's/a/e/' /etc/hosts", // e as replacement text, not a command
		"sed -e 's/a/b/' -e '/x/d' /etc/hosts",
		"sed -n '/start/,/end/p' /etc/hosts",
		"sed '$d' /etc/hosts",
		"sed -n '2~3p' /etc/hosts",
		"sed -n '/x/,+2p' /etc/hosts",
		"sed -n '/x/,~4p' /etc/hosts",
		"sed 'y/abc/xyz/' /etc/hosts",
		"sed -E 's|a+|b|2' /etc/hosts",
		"sed 's/a/b/I' /etc/hosts",
		"sed '/x/Id' /etc/hosts",
		"sed '/x/!d' /etc/hosts",
		"sed -n '/a/{p;q}' /etc/hosts",
		"sed -n '$!{h;d};x;G;p' /etc/hosts",
		"sed ':a;N;$!ba;s/\\n/ /g' /etc/hosts",
		"sed -n 'l40' /etc/hosts",
		"sed 1d /etc/hosts",
		"sed = /etc/hosts",
		"sed '' /etc/hosts",
		"sed --expression=p -n /etc/hosts",
		"sed --expression p /etc/hosts",
		"sed -ne p /etc/hosts",
		"sed -nep /etc/hosts",
		"sed --quiet --regexp-extended 's/a/b/' /etc/hosts",
		"sed -l 80 -n l /etc/hosts",
		"sed --line-length=80 l /etc/hosts",
		"sed -s -u -z p /etc/hosts",
		"sed --sandbox --debug p /etc/hosts",
		"sed -- p /etc/hosts",
		"sed -n '/a/{/b/{p}}' /etc/hosts",
	}
	refused := []scriptCase{
		{"sed -i 's/a/b/' /etc/hosts", whyOption},
		{"sed -ie 's/a/b/' /etc/hosts", whyOption},
		{"sed --in-place 's/a/b/' /etc/hosts", whyOption},
		{"sed -f prog.sed /etc/hosts", whyOption},
		{"sed --file=prog.sed /etc/hosts", whyOption},
		{"sed --follow-symlinks p /etc/hosts", whyOption},
		{"sed 's/a/b/w /tmp/out' /etc/hosts", whyScript},
		{"sed 'w /tmp/out' /etc/hosts", whyScript},
		{"sed 'p;w /tmp/out' /etc/hosts", whyScript},
		{"sed -n -e p -e 'W /tmp/out' /etc/hosts", whyScript},
		{"sed 'e id' /etc/hosts", whyScript},
		{"sed 's/a/id/e' /etc/hosts", whyScript},
		{"sed '1r /etc/shadow' /etc/hosts", whyScript},
		{"sed 'R /etc/shadow' /etc/hosts", whyScript},
		{"sed 'a text' /etc/hosts", whyScript},
		{"sed 'b end; w /tmp/out' /etc/hosts", whyScript},
		{"sed 'b end w /tmp/out' /etc/hosts", whyScript},
		{"sed '{p' /etc/hosts", whyScript},
		{"sed 'p}' /etc/hosts", whyScript},
		{"sed 's/a/b' /etc/hosts", whyScript},
		{`sed 's\a\b\' /etc/hosts`, whyScript},
		{"sed 'y/ab/x' /etc/hosts", whyScript},
		{"sed '1,' /etc/hosts", whyScript},
		{"sed '/x/,+p' /etc/hosts", whyScript},
		{"sed '/x' /etc/hosts", whyScript},
		{"sed ':' /etc/hosts", whyScript},
		{"sed 'p x' /etc/hosts", whyScript},
		{"sed '1!' /etc/hosts", whyScript},
		{"sed", ""},
		{"sed -n", ""},
		{"sed -e", ""},
		{"sed -n -e", ""},
		// Quoting does not hide a command from the check.
		{`sed "s/a/b/;w /tmp/out" /etc/hosts`, whyScript},
		{`sed s/a/b/\;w\ /tmp/out /etc/hosts`, whyScript},
		{"sed 's/a/b/'w' /tmp/out' /etc/hosts", whyScript},
	}
	runScripts(t, allowed, refused)
}

func TestAwkScripts(t *testing.T) {
	allowed := []string{
		"awk '{print $1}' /etc/hosts",
		"awk -F: '{print $1}' /etc/passwd",
		"awk -F : '{print $1}' /etc/passwd",
		"awk -F'\\t' '{print $2}' /etc/hosts",
		"awk -v n=3 'NR<=n' /etc/hosts",
		"awk -vn=3 'NR<=n' /etc/hosts",
		"awk 'NR%2==0' /etc/hosts",
		"awk '/error/ {c++} END {print c}' /var/log/syslog",
		"awk '{ if ($3 > 100) print $1 }' /etc/hosts",
		"awk '{print ($1 > 2)}' /etc/hosts",
		"awk '{printf \"%s\\n\", $2}' /etc/hosts",
		"awk 'BEGIN{FS=\":\"} {print $1}' /etc/passwd",
		"awk '{s+=$2} END{print s/NR}' /etc/hosts",
		"awk '$1 ~ /^web[0-9]+$/' /etc/hosts",
		"awk '/[[:alpha:]]+/' /etc/hosts",
		"awk '/[]x]/' /etc/hosts",
		"awk 'length($0) > 80' /etc/hosts",
		"awk '{ a[$1]++ } END { for (k in a) print k, a[k] }' /etc/hosts",
		"awk '{print 1e5, 1.5}' /etc/hosts",
		"awk '$1 == \"web1\" || $1 == \"web2\"' /etc/hosts",
		"awk '# count\n{n++}\nEND {print n}' /etc/hosts",
		"awk '{x = $1 ,\n y = $2}' /etc/hosts",
		"awk '{print \\\n $1}' /etc/hosts",
		"awk -e '{print}' /etc/hosts",
		"awk -e '{' -e 'print }' /etc/hosts",
		"awk --posix '{print}' /etc/hosts",
		"awk -S -b -N '{print}' /etc/hosts",
		"awk -- '{print}' /etc/hosts",
		"gawk '{print}' /etc/hosts",
		"mawk '{print}' /etc/hosts",
	}
	refused := []scriptCase{
		{"awk '{system(\"id\")}' /etc/hosts", whyScript},
		{"awk '{getline < \"/etc/shadow\"}' /etc/hosts", whyScript},
		{"awk 'BEGIN{while ((getline line) > 0) print line}'", whyScript},
		{"awk '{\"id\" | getline x}' /etc/hosts", whyScript},
		{"awk '{print | \"sh\"}' /etc/hosts", whyScript},
		{"awk '{print > \"/tmp/x\"}' /etc/hosts", whyScript},
		{"awk '{print >> \"/tmp/x\"}' /etc/hosts", whyScript},
		{"awk '{printf \"x\" > \"/dev/stderr\"}' /etc/hosts", whyScript},
		{"awk '@include \"x\"' /etc/hosts", whyScript},
		{"awk 'BEGIN { x = 1e5system(\"id\") }'", whyUnclear},
		{"awk '{print \"open}' /etc/hosts", whyUnclear},
		{"awk ')' /etc/hosts", whyUnclear},
		{"awk '/abc' /etc/hosts", whyUnclear},
		{"awk '/[/]/' /etc/hosts", whyUnclear},
		{"awk '/[[:a/b:]]/' /etc/hosts", whyUnclear},
		{"awk '{x++ / 2}' /etc/hosts", whyUnclear},
		{"awk '{if (x) /re/}' /etc/hosts", whyUnclear},
		{"awk '{x = 1 \\ 2}' /etc/hosts", whyUnclear},
		{"awk '\x01' /etc/hosts", whyUnclear},
		{"awk -f prog.awk /etc/hosts", whyOption},
		{"awk --exec prog.awk /etc/hosts", whyOption},
		{"awk --field-separator=: '{print}' /etc/hosts", whyOption},
		{"awk -l x '{print}' /etc/hosts", whyOption},
		{"awk", ""},
		{"awk -F:", ""},
		{"awk --", ""},
		{"awk -e", ""},
		// Quoting does not hide a call from the check.
		{`awk "{system(\"id\")}" /etc/hosts`, whyScript},
		{"awk '{sys''tem(\"id\")}' /etc/hosts", whyScript},
		{"awk -e '{print' -e '| \"sh\"}' /etc/hosts", whyScript},
	}
	runScripts(t, allowed, refused)
}
