package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/models"
)

// row shows a run item as group user>root/os "command" header flags.
func row(r models.RunItem) string {
	s := pkgman.Fmt_Sprintf("%d %s>%s/%s %q %q t%d", r.Group, r.UserCmd, r.RootCmd, r.RootOSCmd, r.Command, r.Header, r.TimeoutSec)
	if r.Elevate {
		s += " sudo"
	}
	if r.Aggregate {
		s += " agg"
	}
	if r.ParentNote != "" {
		s += " note"
	}
	if r.Type != models.ResponseNormal {
		s += " " + r.Type.String()
	}
	return s
}

func plan(t *testing.T, db *dbman.DB, action string) (models.Plan, *models.AppError) {
	t.Helper()
	items, err := Resolve(db, parse(t, action))
	if err != nil {
		t.Fatalf("Resolve(%q): %v", action, err)
	}
	return BuildPlan(db, action, items)
}

func TestBuildPlan(t *testing.T) {
	db := testDB(t)
	cases := map[string][]string{
		// One command with two OS commands: one output group.
		"uptime": {
			`0 uptime>uptime/up_uptime "uptime" "Uptime" t10 sudo`,
			`0 uptime>uptime/up_who "who" "Users" t10`,
		},
		"du":     {`0 du>du/disk_du "du -sh /var" "Var size" t30 sudo`},
		"df":     {`0 df>df/disk_df "df -h" "Disk usage" t10`},
		"inodes": {`0 inodes>inodes/disk_df "df -h" "Disk usage" t10`},
		"solo":   {`0 solo>solo/disk_df "df -h" "Disk usage" t10`},
		// A parent runs its children; a parent note and a missing platform
		// become notes.
		"disk": {
			`0 disk>df/disk_df "df -h" "Disk usage" t10 agg`,
			`1 disk>du/disk_du "du -sh /var" "Var size" t30 sudo agg`,
			`2 disk>inodes/ "echo 'Run df -i on its own'" "inodes" t0 agg note`,
			`3 disk>winonly/ "echo 'Not available for linux'" "winonly" t0 agg note`,
		},
		// An alias naming a command.
		"up": {
			`0 up>uptime/up_uptime "uptime" "Uptime" t10 sudo agg`,
			`0 up>uptime/up_who "who" "Users" t10 agg`,
		},
		// An alias naming a parent and a command.
		"check": {
			`0 check>df/disk_df "df -h" "Disk usage" t10 agg`,
			`1 check>du/disk_du "du -sh /var" "Var size" t30 sudo agg`,
			`2 check>inodes/ "echo 'Run df -i on its own'" "inodes" t0 agg note`,
			`3 check>winonly/ "echo 'Not available for linux'" "winonly" t0 agg note`,
			`4 check>ip/net_ip "ip addr" "Addresses" t10 agg`,
		},
		// An alias naming a child directly runs it; a missing platform is a note.
		"note": {
			`0 note>inodes/disk_df "df -h" "Disk usage" t10 agg`,
			`1 note>winonly/ "echo 'Not available for linux'" "winonly" t0 agg note`,
		},
		// Several items, each with its own format.
		"json-up,df,yaml-ip": {
			`0 up>uptime/up_uptime "uptime" "Uptime" t10 sudo agg json`,
			`0 up>uptime/up_who "who" "Users" t10 agg json`,
			`1 df>df/disk_df "df -h" "Disk usage" t10`,
			`2 ip>ip/net_ip "ip addr" "Addresses" t10 yaml`,
		},
		"csv=df,df": {
			`0 df>df/disk_df "df -h" "Disk usage" t10 csv`,
			`1 df>df/disk_df "df -h" "Disk usage" t10 csv`,
		},
	}
	for action, want := range cases {
		p, err := plan(t, db, action)
		if err != nil {
			t.Errorf("%q: %v", action, err)
			continue
		}
		var got []string
		for _, r := range p.Items {
			got = append(got, row(r))
		}
		if pkgman.Strings_Join(got, "\n") != pkgman.Strings_Join(want, "\n") {
			t.Errorf("%q:\n%s\nwant:\n%s", action, pkgman.Strings_Join(got, "\n"), pkgman.Strings_Join(want, "\n"))
		}
		if p.ActionRaw != action {
			t.Errorf("ActionRaw %q", p.ActionRaw)
		}
	}

	// Error matches come from the DB default and the section.
	p, _ := plan(t, db, "du,uptime")
	if pkgman.Strings_Join(p.Items[0].ErrMatch, "|") != "not found|no such file" || pkgman.Strings_Join(p.Items[1].ErrMatch, "|") != "not found" {
		t.Errorf("err match %v %v", p.Items[0].ErrMatch, p.Items[1].ErrMatch)
	}
	// Notes carry no error match and no sudo.
	p, _ = plan(t, db, "disk")
	if len(p.Items[2].ErrMatch) != 0 || p.Items[2].Elevate {
		t.Errorf("note %+v", p.Items[2])
	}
}

func TestPlanFlags(t *testing.T) {
	db := testDB(t)
	for action, want := range map[string][2]bool{
		"df": {false, false}, "uptime": {true, false}, "du": {true, false}, "ip": {false, true},
		"check": {true, true}, "df,ip": {false, true}, "note": {false, false}, "disk": {true, false},
	} {
		p, err := plan(t, db, action)
		if err != nil || p.NeedsElevation != want[0] || p.Sensitive != want[1] {
			t.Errorf("%q: sudo %v sensitive %v %v", action, p.NeedsElevation, p.Sensitive, err)
		}
	}
}

func TestPlanErrors(t *testing.T) {
	db := testDB(t)
	_, err := plan(t, db, "winonly")
	wantID(t, err, "argman.not_available")
	if err.Args["item"] != "winonly" || err.Args["platform"] != "linux" {
		t.Errorf("args %v", err.Args)
	}
	_, err = plan(t, db, "df,winonly")
	wantID(t, err, "argman.not_available")

	// An OS command that is not loaded.
	item := ResolvedItem{ActionItem: models.ActionItem{Name: "x"}}
	_, err = runItems(db, item, planned{cmd: &dbman.Command{Name: "x", OSIDs: []string{"missing"}, Available: true}})
	wantID(t, err, "errman.internal")
}

func TestExpandAndWrap(t *testing.T) {
	db := testDB(t)
	got := expand(db, db.Resolve("check"))
	var names []string
	for _, p := range got {
		names = append(names, pkgman.Fmt_Sprintf("%s:%v:%v", p.cmd.Name, p.aggregate, p.viaParent))
	}
	if pkgman.Strings_Join(names, " ") != "df:true:true du:true:true inodes:true:true winonly:true:true ip:true:false" {
		t.Errorf("expand check: %v", names)
	}
	if got := expand(db, db.Resolve("df")); len(got) != 1 || got[0].aggregate || got[0].viaParent {
		t.Errorf("expand df: %+v", got)
	}
	if got := expand(db, db.Resolve("disk")); len(got) != 4 || !got[0].aggregate || !got[0].viaParent {
		t.Errorf("expand disk: %+v", got)
	}
	if got := wrap(nil, true, true); len(got) != 0 {
		t.Error("wrap nil")
	}
}

func TestRequireTarget(t *testing.T) {
	one, two := parse(t, "df"), parse(t, "df,up")
	for _, arg := range []string{"web1", "web1,web2", ",web1", "\tweb1", "web=3"} {
		if err := RequireTarget(RawArgs{Action: "df", TargetArg: arg}, one); err != nil {
			t.Errorf("%q: %v", arg, err)
		}
	}
	for _, arg := range []string{"", " ", ",", ", ,", " web1", "\t"} {
		err := RequireTarget(RawArgs{Action: "df", TargetArg: arg}, one)
		wantID(t, err, "argman.arg_missing")
		if err.Args["item"] != "df" {
			t.Errorf("args %v", err.Args)
		}
	}
	err := RequireTarget(RawArgs{Action: "df,up"}, two)
	wantID(t, err, "argman.args_missing")
	if err.Args["item"] != "df,up" {
		t.Errorf("args %v", err.Args)
	}
}
