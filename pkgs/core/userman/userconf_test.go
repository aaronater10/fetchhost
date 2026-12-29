package userman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// conf is a full user.conf with the given settings lines and accounts.
func conf(settings, accounts string) string {
	base := map[string]string{
		"default_account": `"alice"`, "terminal_title": "false", "password_verification": "true",
		"confirm_sensitive": "true", "store_key_passphrase": "true", "confirm_updates": "true", "update_notices": "true",
		"host_key_policy": `"accept-new"`, "max_jobs_at_time": "0", "max_targets": "0", "max_output_mb": "0",
		"command_timeout_sec": "0", "exec_shell": "[]", "custom_db_acknowledged": "false", "custom_db_dir": `""`,
	}
	order := []string{"default_account", "terminal_title", "password_verification", "confirm_sensitive",
		"store_key_passphrase", "confirm_updates", "update_notices", "host_key_policy", "max_jobs_at_time", "max_targets",
		"max_output_mb", "command_timeout_sec", "exec_shell", "custom_db_acknowledged", "custom_db_dir"}
	for _, line := range pkgman.Strings_Split(settings, "\n") {
		if k, v, ok := pkgman.Strings_Cut(line, "="); ok {
			if _, known := base[k]; !known {
				order = append(order, k)
			}
			base[k] = v
		}
	}
	var parts []string
	for _, k := range order {
		if base[k] != "-" {
			parts = append(parts, `"`+k+`": `+base[k])
		}
	}
	if accounts == "" {
		accounts = `"alice": {"ssh_username": "alice", "auth": "password", "ssh_key_file": "", "ssh_cert_file": "",
			"secrets": {}, "key_created": "2026-01-02T03:04:05Z", "created": "2026-01-02T03:04:05Z"}`
	}
	return "{\n\"schema\": 1,\n\"settings\": {\n" + pkgman.Strings_Join(parts, ",\n") + "\n},\n\"accounts\": {" + accounts + "}\n}\n"
}

func loadText(t *testing.T, text string) (Store, *UserConf, error) {
	t.Helper()
	st := newStore(t)
	writeFile(t, st.ConfFile, text, 0o600)
	uc, err := st.Load()
	return st, uc, err
}

func TestDefaults(t *testing.T) {
	st := newStore(t)
	uc := st.Defaults()
	want := Settings{PasswordVerification: true, StoreKeyPassphrase: true, ConfirmSensitive: true,
		ConfirmUpdates: true, UpdateNotices: true, HostKeyPolicy: "accept-new", ExecShell: []string{}}
	if uc.Schema != 1 || len(uc.Accounts) != 0 || uc.Accounts == nil || !sameSettings(uc.Settings, want) {
		t.Errorf("got %+v", uc)
	}
	// A missing file is the defaults.
	got, err := st.Load()
	if err != nil || !sameSettings(got.Settings, want) || exists(st.ConfFile) {
		t.Errorf("missing file: %+v %v", got, err)
	}
}

func sameSettings(a, b Settings) bool {
	x, _ := pkgman.JSON_Marshal(a)
	y, _ := pkgman.JSON_Marshal(b)
	return string(x) == string(y)
}

func TestLoadGood(t *testing.T) {
	text := "// my notes\n" + conf("terminal_title=true\nmax_jobs_at_time=20\nexec_shell=[\"bash\", \"-lc\"]\nhost_key_policy=\"strict\"\nconfirm_updates=false\nupdate_notices=false", "")
	text = pkgman.Strings_Replace(text, `"max_targets"`, "   // indented note\n\"max_targets\"", 1)
	_, uc, err := loadText(t, text)
	if err != nil {
		t.Fatal(err)
	}
	s := uc.Settings
	if !s.TerminalTitle || s.MaxJobsAtTime != 20 || s.HostKeyPolicy != "strict" || s.ConfirmUpdates || s.UpdateNotices ||
		pkgman.Strings_Join(s.ExecShell, " ") != "bash -lc" || s.DefaultAccount != "alice" || len(uc.Added) != 0 {
		t.Errorf("settings %+v added %v", s, uc.Added)
	}
	a := uc.Accounts["alice"]
	if a.SSHUsername != "alice" || a.Auth != models.AuthPassword || a.Created.Year() != 2026 {
		t.Errorf("account %+v", a)
	}

	// Two names that differ only in case are two FH users: names match exactly.
	acc := `"alice": {"auth": "password"}, "Alice": {"auth": "key"}`
	if _, uc, err := loadText(t, conf("", acc)); err != nil || len(uc.Accounts) != 2 {
		t.Errorf("case: %v", err)
	}

	// Missing settings keep their defaults and are listed.
	_, uc, err = loadText(t, conf("terminal_title=-\nconfirm_updates=-\nupdate_notices=-", ""))
	if err != nil || pkgman.Strings_Join(uc.Added, ",") != "terminal_title,confirm_updates,update_notices" || !uc.Settings.ConfirmUpdates || !uc.Settings.UpdateNotices {
		t.Errorf("added %v %v", uc.Added, err)
	}
	if _, uc, err := loadText(t, `{"schema": 1}`); err != nil || len(uc.Added) != 15 || uc.Settings.ExecShell == nil {
		t.Errorf("schema only: %v", err)
	}
}

func TestLoadRefused(t *testing.T) {
	type want struct{ id, setting, detail string }
	cases := map[string]struct {
		text string
		want want
	}{
		"empty file":          {"", want{"userman.conf_invalid", "", "the file is empty"}},
		"only comments":       {"// nothing\n", want{"userman.conf_invalid", "", "the file is empty"}},
		"syntax error":        {"{\n\"schema\": 1,\n\"settings\": {,}\n}", want{"userman.conf_invalid", "", "line 3"}},
		"extra data":          {conf("", "") + "{}", want{"userman.conf_invalid", "", "extra data"}},
		"no schema":           {`{"settings": {}}`, want{"userman.conf_invalid", "", `"schema" must be 1`}},
		"other schema":        {`{"schema": 2}`, want{"userman.conf_invalid", "", `"schema" must be 1`}},
		"unknown top key":     {`{"schema": 1, "extra": 1}`, want{"userman.conf_invalid", "", "extra"}},
		"repeated top key":    {`{"schema": 1, "schema": 1}`, want{"userman.conf_invalid", "", `"schema" appears twice`}},
		"repeated setting":    {pkgman.Strings_Replace(conf("", ""), `"max_targets": 0`, `"max_targets": 0, "terminal_title": true`, 1), want{"userman.conf_invalid", "", `"terminal_title" appears twice in settings`}},
		"repeated in account": {conf("", `"alice": {"auth": "key", "auth": "password"}`), want{"userman.conf_invalid", "", `"auth" appears twice in accounts.alice`}},
		"repeated account":    {conf("", `"alice": {"auth": "key"}, "alice": {"auth": "key"}`), want{"userman.conf_invalid", "", `"alice" appears twice in accounts`}},
		"bool as text":        {conf("terminal_title=\"yes\"", ""), want{"userman.setting_bad", "terminal_title", "true or false"}},
		"bool as null":        {conf("confirm_sensitive=null", ""), want{"userman.setting_bad", "confirm_sensitive", "true or false"}},
		"confirm_updates bad": {conf("confirm_updates=\"true\"", ""), want{"userman.setting_bad", "confirm_updates", "true or false"}},
		"update_notices bad":  {conf("update_notices=\"no\"", ""), want{"userman.setting_bad", "update_notices", "true or false"}},
		"confirm_updates 1":   {conf("confirm_updates=1", ""), want{"userman.setting_bad", "confirm_updates", "true or false"}},
		"number as text":      {conf("max_targets=\"10\"", ""), want{"userman.setting_bad", "max_targets", "whole number"}},
		"number with point":   {conf("max_targets=1.5", ""), want{"userman.setting_bad", "max_targets", "whole number"}},
		"text as number":      {conf("default_account=5", ""), want{"userman.setting_bad", "default_account", "double quotes"}},
		"list as text":        {conf("exec_shell=\"bash\"", ""), want{"userman.setting_bad", "exec_shell", "list of text"}},
		"list with a number":  {conf("exec_shell=[\"bash\", 1]", ""), want{"userman.setting_bad", "exec_shell", "list of text"}},
		"list empty part":     {conf("exec_shell=[\"bash\", \" \"]", ""), want{"userman.setting_bad", "exec_shell", "non-empty parts"}},
		"policy empty":        {conf("host_key_policy=\"\"", ""), want{"userman.setting_bad", "host_key_policy", "accept-new"}},
		"policy other case":   {conf("host_key_policy=\"Strict\"", ""), want{"userman.setting_bad", "host_key_policy", "accept-new"}},
		"policy unknown":      {conf("host_key_policy=\"ask\"", ""), want{"userman.setting_bad", "host_key_policy", "accept-new"}},
		"jobs negative":       {conf("max_jobs_at_time=-1", ""), want{"userman.setting_bad", "max_jobs_at_time", "0 to 500"}},
		"jobs too high":       {conf("max_jobs_at_time=501", ""), want{"userman.max_jobs_too_high", "", ""}},
		"targets too high":    {conf("max_targets=100001", ""), want{"userman.setting_bad", "max_targets", "0 to 100000"}},
		"output too high":     {conf("max_output_mb=21", ""), want{"userman.setting_bad", "max_output_mb", "0 to 20"}},
		"timeout too high":    {conf("command_timeout_sec=3601", ""), want{"userman.setting_bad", "command_timeout_sec", "0 to 3600"}},
		"timeout negative":    {conf("command_timeout_sec=-5", ""), want{"userman.setting_bad", "command_timeout_sec", "0 to 3600"}},
		"bad FH user name":    {conf("", `"-alice": {"auth": "key"}`), want{"userman.conf_invalid", "", `"-alice" is not allowed`}},
		"long FH user name":   {conf("", `"`+pkgman.Strings_Repeat("a", 33)+`": {"auth": "key"}`), want{"userman.conf_invalid", "", "is not allowed"}},
		"unknown auth":        {conf("", `"alice": {"auth": "token"}`), want{"userman.account_bad", "", `unknown "auth"`}},
		"no auth":             {conf("", `"alice": {}`), want{"userman.account_bad", "", `unknown "auth"`}},
		"unknown account key": {conf("", `"alice": {"auth": "key", "pin": "1"}`), want{"userman.account_bad", "", "pin"}},
		"account wrong type":  {conf("", `"alice": {"auth": "key", "secrets": []}`), want{"userman.account_bad", "", "is not valid"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			st, _, err := loadText(t, c.text)
			e := asAppError(t, err)
			if e.ID != c.want.id {
				t.Fatalf("got %s %v (%v)", e.ID, e.Args, e)
			}
			if e.Args["file"] != st.ConfFile {
				t.Errorf("file %q", e.Args["file"])
			}
			if c.want.setting != "" && e.Args["setting"] != c.want.setting {
				t.Errorf("setting %q", e.Args["setting"])
			}
			detail := e.Args["reason"]
			if e.Cause != nil {
				detail += e.Cause.Error()
			}
			if !pkgman.Strings_Contains(detail, c.want.detail) {
				t.Errorf("detail %q, want %q", detail, c.want.detail)
			}
			if e.ID == "userman.account_bad" && e.Args["account"] != "alice" {
				t.Errorf("account %q", e.Args["account"])
			}
		})
	}

	// A user.conf that cannot be read.
	st := newStore(t)
	pkgman.OS_MkdirAll(st.ConfFile, 0o700)
	_, err := st.Load()
	wantID(t, err, "tools.file_read")
}

// A setting from another version is ignored with a warning and stays in the
// file, so moving between versions does not lose it.
func TestUnknownSettings(t *testing.T) {
	st, uc, err := loadText(t, conf("zoom={\"level\": [1, \"a\"]}\ncolour=\"red\"\nmax_targets=7", ""))
	if err != nil {
		t.Fatal(err)
	}
	if uc.Settings.MaxTargets != 7 || uc.Settings.DefaultAccount != "alice" || len(uc.Added) != 0 {
		t.Errorf("known settings %+v added %v", uc.Settings, uc.Added)
	}
	want := `Ignored settings in "` + st.ConfFile + `" that this version does not know: "colour", "zoom"`
	if got := st.UnknownText(uc); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}

	// Saved twice, as two account changes would do.
	for range 2 {
		uc.Settings.MaxTargets++
		if err := st.Save(uc); err != nil {
			t.Fatal(err)
		}
		if uc, err = st.Load(); err != nil {
			t.Fatal(err)
		}
	}
	if string(uc.Unknown["colour"]) != `"red"` || string(uc.Unknown["zoom"]) != `{"level":[1,"a"]}` || uc.Settings.MaxTargets != 9 {
		t.Errorf("after saving: %s, targets %d", uc.Unknown, uc.Settings.MaxTargets)
	}
	data, _ := pkgman.OS_ReadFile(st.ConfFile)
	if n := pkgman.Strings_Count(string(data), "// not known by this version"); n != 2 {
		t.Errorf("%d comments in\n%s", n, data)
	}

	// Names that differ only in case are not the same setting, and odd names
	// are shown safely.
	st, uc, err = loadText(t, conf("Terminal_Title=true\n\\u001b[31m=1", ""))
	if err != nil || uc.Settings.TerminalTitle || pkgman.Strings_Contains(st.UnknownText(uc), "\x1b[") {
		t.Errorf("%v %q", err, st.UnknownText(uc))
	}
	if err := st.Save(uc); err != nil {
		t.Fatal(err)
	}
	if uc, err = st.Load(); err != nil || len(uc.Unknown) != 2 {
		t.Errorf("odd names: %v %v", uc, err)
	}

	// Nothing unknown, nothing to say. A bad known setting is still refused.
	if st, uc, err := loadText(t, conf("", "")); err != nil || st.UnknownText(uc) != "" {
		t.Errorf("%v", err)
	}
	_, _, err = loadText(t, conf("colour=true\nmax_targets=-1", ""))
	wantID(t, err, "userman.setting_bad")
}

func TestSave(t *testing.T) {
	st := newStore(t)
	// Save does not make the folder; in the app the keys or state folder
	// is always made first.
	pkgman.OS_MkdirAll(pkgman.Path_filepath_Dir(st.ConfFile), 0o700)
	uc := st.Defaults()
	uc.Settings.DefaultAccount = "alice"
	uc.Settings.ExecShell = nil
	uc.Settings.MaxOutputMB = 5
	uc.Accounts["alice"] = Account{SSHUsername: "svc-fetch", Auth: models.AuthBoth, SSHKeyFile: "/keys/id",
		Secrets: map[string]string{FieldPassword: "blob"}, Created: stamp(), KeyCreated: stamp()}
	if err := st.Save(uc); err != nil {
		t.Fatal(err)
	}
	if p := perm(t, st.ConfFile); p != 0o600 {
		t.Errorf("mode %o", p)
	}
	data, _ := pkgman.OS_ReadFile(st.ConfFile)
	if !pkgman.Strings_Contains(string(data), "// true = ask app or DB before update") {
		t.Error("no comments written")
	}
	got, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !sameSettings(got.Settings, uc.Settings) || len(got.Added) != 0 {
		t.Errorf("settings changed:\n%+v\n%+v", got.Settings, uc.Settings)
	}
	a, b := got.Accounts["alice"], uc.Accounts["alice"]
	if a.SSHUsername != b.SSHUsername || a.Auth != b.Auth || a.SSHKeyFile != b.SSHKeyFile ||
		a.Secrets[FieldPassword] != "blob" || !a.Created.Equal(b.Created) {
		t.Errorf("account changed: %+v", a)
	}
	if left, _ := pkgman.OS_ReadDir(pkgman.Path_filepath_Dir(st.ConfFile)); len(left) != 1 {
		t.Errorf("folder holds %d entries", len(left))
	}

	// A bad value is not written.
	uc.Settings.HostKeyPolicy = "ask"
	wantID(t, st.Save(uc), "userman.setting_bad")
	uc.Settings.HostKeyPolicy = "strict"
	uc.Accounts["-x"] = Account{Auth: models.AuthKey}
	wantID(t, st.Save(uc), "userman.account_name_bad")
	if now, _ := pkgman.OS_ReadFile(st.ConfFile); string(now) != string(data) {
		t.Error("the file changed after a refused save")
	}

	// Nil accounts are written as an empty object.
	uc = st.Defaults()
	uc.Accounts = nil
	if err := st.Save(uc); err != nil {
		t.Fatal(err)
	}
	if got, err := st.Load(); err != nil || len(got.Accounts) != 0 {
		t.Errorf("%v", err)
	}
}

func TestStripComments(t *testing.T) {
	in := "a\n  // x\n\t//y\n\"u\": \"http://x\" // kept\n"
	if got := string(stripComments([]byte(in))); got != "a\n\n\n\"u\": \"http://x\" // kept\n" {
		t.Errorf("got %q", got)
	}
}
