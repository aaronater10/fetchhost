package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// Schema is the user.conf layout version.
const Schema = 1

// UserConf is the content of user.conf.
type UserConf struct {
	Schema   int
	Settings Settings
	Accounts map[string]Account

	// Added lists settings the file did not have and that were filled in
	// with defaults. Save writes them into the file.
	Added []string

	// Unknown holds settings this version does not know, such as those of a
	// newer version. They are not used, and Save keeps them in the file.
	Unknown map[string]pkgman.JSON_RawMessage
}

// Settings are the user's own settings. A 0 or empty value means the app
// conf value.
type Settings struct {
	DefaultAccount       string
	TerminalTitle        bool
	PasswordVerification bool
	StoreKeyPassphrase   bool
	ConfirmSensitive     bool
	ConfirmUpdates       bool
	UpdateNotices        bool
	HostKeyPolicy        string
	MaxJobsAtTime        int
	MaxTargets           int
	MaxOutputMB          int
	CommandTimeoutSec    int
	ExecShell            []string
	CustomDBAcknowledged bool
	CustomDBDir          string
}

// Account is one saved sign-in.
type Account struct {
	SSHUsername string            `json:"ssh_username"`
	Auth        models.AuthMode   `json:"auth"`
	SSHKeyFile  string            `json:"ssh_key_file"`
	SSHCertFile string            `json:"ssh_cert_file"`
	Secrets     map[string]string `json:"secrets"` // field -> sealed blob
	KeyCreated  pkgman.Time_Time  `json:"key_created"`
	Created     pkgman.Time_Time  `json:"created"`
}

// setting is one entry of the settings object, in file order.
type setting struct {
	key     string
	comment string
	ptr     any // pointer to the field in Settings, or an unknown setting's value
}

func (st Store) settingList(s *Settings) []setting {
	c := st.Conf
	return []setting{
		{"default_account", "FH user used when a target has no fh-user@", &s.DefaultAccount},
		{"terminal_title", "true = show fh-user@host in the terminal title (sends escape codes)", &s.TerminalTitle},
		{"password_verification", "true = check the login once every 24 hours; false = never check", &s.PasswordVerification},
		{"confirm_sensitive", "true = ask before running sensitive commands", &s.ConfirmSensitive},
		{"store_key_passphrase", "true = store a key's passphrase encrypted; false = ask every run", &s.StoreKeyPassphrase},
		{"confirm_updates", "true = ask app or DB before update and version-*; false = never ask (for scripts)", &s.ConfirmUpdates},
		{"update_notices", "true = look for new app and DB versions once a day and show them in fh and fh help; false = never look", &s.UpdateNotices},
		{"host_key_policy", "accept-new, strict or accept-all (accept-all turns host verification off)", &s.HostKeyPolicy},
		{"max_jobs_at_time", pkgman.Fmt_Sprintf("Hosts worked on at once; 0 = default (%d); at most %d. Many logins at once can look like an attack: talk to your security team first",
			c.Jobman.MaxJobsAtTime, c.Jobman.MaxJobsLimit), &s.MaxJobsAtTime},
		{"max_targets", pkgman.Fmt_Sprintf("Hosts one run may expand to; 0 = default (%d); at most %d",
			c.Argman.MaxTargets, c.Argman.MaxTargetsLimit), &s.MaxTargets},
		{"max_output_mb", pkgman.Fmt_Sprintf("Output one command may return before it is cut; 0 = default (%d); at most %d. More uses more memory: worst case is limit x commands x all hosts",
			c.Conman.MaxOutputMB, c.Conman.MaxOutputLimitMB), &s.MaxOutputMB},
		{"command_timeout_sec", pkgman.Fmt_Sprintf("Seconds per command; 0 = default (%d); at most %d",
			c.Conman.CommandTimeoutSec, c.Conman.CommandTimeoutLimitSec), &s.CommandTimeoutSec},
		{"exec_shell", `Shell used on the host, for example ["bash","-lc"]; empty = default`, &s.ExecShell},
		{"custom_db_acknowledged", "true = you accepted the notice for your own custom commands", &s.CustomDBAcknowledged},
		{"custom_db_dir", "Folder your custom DB files are read from; empty = default (~/.fetchhost/custom)", &s.CustomDBDir},
	}
}

// Defaults is a new user.conf: app conf defaults and no accounts.
func (st Store) Defaults() *UserConf {
	u := st.Conf.User
	return &UserConf{
		Schema: Schema,
		Settings: Settings{
			TerminalTitle:        u.TerminalTitle,
			PasswordVerification: u.PasswordVerification,
			StoreKeyPassphrase:   u.StoreKeyPassphrase,
			ConfirmSensitive:     u.ConfirmSensitive,
			ConfirmUpdates:       u.ConfirmUpdates,
			UpdateNotices:        u.UpdateNotices,
			HostKeyPolicy:        st.Conf.Conman.HostKeyPolicy,
			ExecShell:            []string{},
		},
		Accounts: map[string]Account{},
	}
}

////////////////////////////////////////////////////////////////////
// Load

// Load reads user.conf. A missing file gives the defaults. Lines whose first
// non-space characters are // are skipped; the rest must be strict JSON.
// Every known setting is checked, and a bad one is an error, never fixed.
func (st Store) Load() (*UserConf, error) {
	data, err := pkgman.OS_ReadFile(st.ConfFile)
	if pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		return st.Defaults(), nil
	}
	if err != nil {
		return nil, models.NewAppError("tools.file_read", err).With("path", st.ConfFile)
	}
	data = stripComments(data)

	if err := checkRepeats(data); err != nil {
		return nil, st.invalid(jsonDetail(data, err))
	}
	var top struct {
		Schema   *int                              `json:"schema"`
		Settings map[string]pkgman.JSON_RawMessage `json:"settings"`
		Accounts map[string]pkgman.JSON_RawMessage `json:"accounts"`
	}
	if err := decodeStrict(data, &top); err != nil {
		return nil, st.invalid(jsonDetail(data, err))
	}
	if top.Schema == nil || *top.Schema != Schema {
		return nil, st.invalid(pkgman.Errors_New("\"schema\" must be " + pkgman.Strconv_Itoa(Schema)))
	}

	uc := st.Defaults()
	if err := st.readSettings(uc, top.Settings); err != nil {
		return nil, err
	}
	for name, raw := range top.Accounts {
		a, err := st.readAccount(name, raw)
		if err != nil {
			return nil, err
		}
		uc.Accounts[name] = a
	}
	if err := st.check(uc); err != nil {
		return nil, err
	}
	return uc, nil
}

// readSettings fills uc.Settings from the file. Settings the file lacks keep
// their defaults and are listed in uc.Added. Settings this version does not
// know go into uc.Unknown.
func (st Store) readSettings(uc *UserConf, raw map[string]pkgman.JSON_RawMessage) error {
	list := st.settingList(&uc.Settings)
	known := make(map[string]bool, len(list))
	for _, s := range list {
		known[s.key] = true
		v, ok := raw[s.key]
		if !ok {
			uc.Added = append(uc.Added, s.key)
			continue
		}
		if reason := decodeValue(v, s.ptr); reason != "" {
			return st.badSetting(s.key, reason)
		}
	}
	for key, v := range raw {
		if known[key] {
			continue
		}
		if uc.Unknown == nil {
			uc.Unknown = map[string]pkgman.JSON_RawMessage{}
		}
		uc.Unknown[key] = v
	}
	if uc.Settings.ExecShell == nil {
		uc.Settings.ExecShell = []string{}
	}
	return nil
}

// UnknownText is the warning for settings this version does not know, or ""
// when there are none.
func (st Store) UnknownText(uc *UserConf) string {
	if len(uc.Unknown) == 0 {
		return ""
	}
	return "Ignored settings in \"" + st.ConfFile + "\" that this version does not know: " + quoteNames(unknownKeys(uc))
}

func unknownKeys(uc *UserConf) []string {
	keys := make([]string, 0, len(uc.Unknown))
	for k := range uc.Unknown {
		keys = append(keys, k)
	}
	pkgman.Sort_Strings(keys)
	return keys
}

// decodeValue reads one setting value into ptr, or says why it cannot.
func decodeValue(raw pkgman.JSON_RawMessage, ptr any) string {
	var want string
	switch ptr.(type) {
	case *bool:
		want = "must be true or false"
	case *int:
		want = "must be a whole number"
	case *string:
		want = "must be text in double quotes"
	case *[]string:
		want = `must be a list of text, such as ["bash","-lc"]`
	}
	// null would leave the default in place without an error.
	if pkgman.Strings_TrimSpace(string(raw)) == "null" {
		return want
	}
	if err := pkgman.JSON_Unmarshal(raw, ptr); err != nil {
		return want
	}
	return ""
}

func (st Store) readAccount(name string, raw pkgman.JSON_RawMessage) (Account, error) {
	var a Account
	if !ValidName(name) {
		return a, st.invalid(pkgman.Errors_New("the FH user name " + quoteName(name) +
			" is not allowed: use 1 to 32 letters, digits, dots, dashes or underscores, not starting with a dot or dash"))
	}
	if err := decodeStrict(raw, &a); err != nil {
		return a, st.badAccount(name, "is not valid ("+err.Error()+")")
	}
	return a, nil
}

// check applies the value rules to settings and accounts.
func (st Store) check(uc *UserConf) error {
	s := uc.Settings
	if limit := st.Conf.Jobman.MaxJobsLimit; s.MaxJobsAtTime < 0 || s.MaxJobsAtTime > limit {
		if s.MaxJobsAtTime > limit {
			return models.NewAppError("userman.max_jobs_too_high", nil).
				With("file", st.ConfFile).With("limit", pkgman.Strconv_Itoa(limit))
		}
		return st.badSetting("max_jobs_at_time", "must be 0 to "+pkgman.Strconv_Itoa(limit))
	}
	limited := []struct {
		key        string
		val, limit int
	}{
		{"max_targets", s.MaxTargets, st.Conf.Argman.MaxTargetsLimit},
		{"max_output_mb", s.MaxOutputMB, st.Conf.Conman.MaxOutputLimitMB},
		{"command_timeout_sec", s.CommandTimeoutSec, st.Conf.Conman.CommandTimeoutLimitSec},
	}
	for _, n := range limited {
		if n.val < 0 || n.val > n.limit {
			return st.badSetting(n.key, "must be 0 to "+pkgman.Strconv_Itoa(n.limit)+" (0 = the default)")
		}
	}
	switch s.HostKeyPolicy {
	case models.HostKeyAcceptNew, models.HostKeyStrict, models.HostKeyAcceptAll:
	default:
		return st.badSetting("host_key_policy", `must be "accept-new", "strict" or "accept-all"`)
	}
	for _, part := range s.ExecShell {
		if pkgman.Strings_TrimSpace(part) == "" {
			return st.badSetting("exec_shell", `must be empty or a list of non-empty parts, such as ["bash","-lc"]`)
		}
	}

	for name, a := range uc.Accounts {
		if !ValidName(name) {
			return models.NewAppError("userman.account_name_bad", nil).With("account", quoteName(name))
		}
		if _, ok := models.ParseAuthMode(string(a.Auth)); !ok {
			return st.badAccount(name, `has an unknown "auth" value: use "password", "key" or "both"`)
		}
	}
	return nil
}

// stripComments blanks every line whose first non-space characters are //.
// Lines are kept, so error line numbers still match the file.
func stripComments(data []byte) []byte {
	lines := pkgman.Strings_Split(string(data), "\n")
	for i, line := range lines {
		if pkgman.Strings_HasPrefix(pkgman.Strings_TrimLeft(line, " \t\r"), "//") {
			lines[i] = ""
		}
	}
	return []byte(pkgman.Strings_Join(lines, "\n"))
}

// decodeStrict decodes one JSON value and refuses unknown keys and extra data.
func decodeStrict(data []byte, v any) error {
	dec := pkgman.JSON_NewDecoder(pkgman.Bytes_NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return pkgman.Errors_New("extra data after the end")
	}
	return nil
}

// checkRepeats refuses a key that appears twice in one object. Go's decoder
// would quietly keep the last one.
func checkRepeats(data []byte) error {
	dec := pkgman.JSON_NewDecoder(pkgman.Bytes_NewReader(data))
	dec.UseNumber()
	var walk func(path string) error
	walk = func(path string) error {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch tok {
		case pkgman.JSON_Delim('{'):
			seen := map[string]bool{}
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return err
				}
				key, _ := k.(string)
				if seen[key] {
					return pkgman.Errors_New("\"" + key + "\" appears twice" + where(path))
				}
				seen[key] = true
				if err := walk(join(path, key)); err != nil {
					return err
				}
			}
			_, err = dec.Token()
			return err
		case pkgman.JSON_Delim('['):
			for dec.More() {
				if err := walk(path); err != nil {
					return err
				}
			}
			_, err = dec.Token()
			return err
		}
		return nil
	}
	return walk("")
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func where(path string) string {
	if path == "" {
		return ""
	}
	return " in " + path
}

// jsonDetail adds the line number to a JSON syntax error.
func jsonDetail(data []byte, err error) error {
	var syn *pkgman.JSON_SyntaxError
	if pkgman.Errors_As(err, &syn) {
		n := int(syn.Offset)
		if n > len(data) {
			n = len(data)
		}
		line := 1 + pkgman.Strings_Count(string(data[:n]), "\n")
		return pkgman.Errors_New("line " + pkgman.Strconv_Itoa(line) + ": " + err.Error())
	}
	return err
}

func (st Store) invalid(cause error) error {
	if pkgman.Errors_Is(cause, pkgman.IO_EOF) {
		cause = pkgman.Errors_New("the file is empty")
	}
	return models.NewAppError("userman.conf_invalid", cause).With("file", st.ConfFile)
}

func (st Store) badSetting(key, reason string) error {
	return models.NewAppError("userman.setting_bad", nil).
		With("file", st.ConfFile).With("setting", key).With("reason", reason)
}

func (st Store) badAccount(name, reason string) error {
	return models.NewAppError("userman.account_bad", nil).
		With("file", st.ConfFile).With("account", name).With("reason", reason)
}

////////////////////////////////////////////////////////////////////
// Save

// Save checks uc and writes it to user.conf, with a short comment above each
// setting. Comments a user added are not kept; unknown settings are.
func (st Store) Save(uc *UserConf) error {
	if uc.Settings.ExecShell == nil {
		uc.Settings.ExecShell = []string{}
	}
	if err := st.check(uc); err != nil {
		return err
	}

	var b pkgman.Strings_Builder
	b.WriteString("{\n    \"schema\": " + pkgman.Strconv_Itoa(Schema) + ",\n    \"settings\": {\n")
	list := st.settingList(&uc.Settings)
	for _, key := range unknownKeys(uc) {
		list = append(list, setting{key, "not known by this version, so not used; kept for the version that knows it", uc.Unknown[key]})
	}
	for i, s := range list {
		k, err := pkgman.JSON_Marshal(s.key)
		if err != nil {
			return models.NewAppError("errman.internal", err)
		}
		v, err := pkgman.JSON_Marshal(s.ptr)
		if err != nil {
			return models.NewAppError("errman.internal", err)
		}
		b.WriteString("        // " + s.comment + "\n")
		b.WriteString("        " + string(k) + ": " + string(v))
		if i < len(list)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("    },\n    \"accounts\": ")

	accounts := uc.Accounts
	if accounts == nil {
		accounts = map[string]Account{}
	}
	a, err := pkgman.JSON_MarshalIndent(accounts, "    ", "    ")
	if err != nil {
		return models.NewAppError("errman.internal", err)
	}
	b.Write(a)
	b.WriteString("\n}\n")

	return tools.WriteFileAtomic(st.ConfFile, []byte(b.String()), st.FileMode)
}
