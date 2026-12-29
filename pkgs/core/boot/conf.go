package boot

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

const confName = "fetchhost.conf"

// ParseConf reads and checks an app conf, for tools that work with it.
func ParseConf(data []byte) (models.Conf, *models.AppError) {
	c, _, err := parseConf(data)
	return c, err
}

// parseConf decodes the built-in conf strictly (unknown keys fail) and checks
// its values.
func parseConf(data []byte) (models.Conf, Modes, *models.AppError) {
	var c models.Conf
	var m Modes

	dec := pkgman.JSON_NewDecoder(pkgman.Bytes_NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, m, confError(err.Error())
	}
	if dec.More() {
		return c, m, confError("extra data after the end")
	}

	if err := checkConf(&c); err != "" {
		return c, m, confError(err)
	}

	var bad string
	if m.Dir, bad = parseMode(c.Security.Modes.Dir, "security.modes.dir"); bad != "" {
		return c, m, confError(bad)
	}
	if m.File, bad = parseMode(c.Security.Modes.File, "security.modes.file"); bad != "" {
		return c, m, confError(bad)
	}
	if m.Key, bad = parseMode(c.Security.Modes.Key, "security.modes.key"); bad != "" {
		return c, m, confError(bad)
	}
	return c, m, nil
}

// checkConf returns what is wrong with c, or "".
func checkConf(c *models.Conf) string {
	g := c.General
	required := []struct{ key, val string }{
		{"general.default_os", g.DefaultOS},
		{"general.files.commands", g.Files.Commands},
		{"general.files.alias", g.Files.Alias},
		{"general.files.os_linux", g.Files.OSLinux},
		{"general.files.custom_commands", g.Files.CustomCommands},
		{"general.files.custom_os_linux", g.Files.CustomOSLinux},
		{"general.files.log", g.Files.Log},
		{"general.files.user_conf", g.Files.UserConf},
		{"general.dirs.user_dir", g.Dirs.UserDir},
		{"general.dirs.keys", g.Dirs.Keys},
		{"general.dirs.custom", g.Dirs.Custom},
		{"general.dirs.state", g.Dirs.State},
		{"general.dirs.logs", g.Dirs.Logs},
		{"general.dirs.db_dir", g.Dirs.DBDir},
		{"conman.known_hosts", c.Conman.KnownHosts},
		{"errman.debug_env", c.Errman.DebugEnv},
		{"updates.app_repo", c.Updates.AppRepo},
		{"updates.api_base", c.Updates.APIBase},
		{"updates.db.repo_url", c.Updates.DB.RepoURL},
		{"updates.db.branch", c.Updates.DB.Branch},
	}
	for _, r := range required {
		if pkgman.Strings_TrimSpace(r.val) == "" {
			return r.key + " is missing"
		}
	}

	s := g.SupportedDBSchema
	if s.Min < 1 || s.Min > s.Max {
		return "general.supported_db_schema needs 1 <= min <= max"
	}

	atLeast := []struct {
		key      string
		val, min int
	}{
		{"argman.max_targets", c.Argman.MaxTargets, 1},
		{"jobman.max_jobs_at_time", c.Jobman.MaxJobsAtTime, 1},
		{"conman.connect_timeout_sec", c.Conman.ConnectTimeoutSec, 1},
		{"conman.command_timeout_sec", c.Conman.CommandTimeoutSec, 1},
		{"conman.max_output_mb", c.Conman.MaxOutputMB, 1},
		{"errman.log_rotation_max_mb", c.Errman.LogRotationMaxMB, 1},
		{"errman.log_retention", c.Errman.LogRetention, 0},
		{"updates.keep_previous", c.Updates.KeepPrevious, 0},
		{"updates.connect_timeout_sec", c.Updates.ConnectTimeoutSec, 1},
		{"updates.http_timeout_sec", c.Updates.HTTPTimeoutSec, 1},
		{"updates.max_download_mb", c.Updates.MaxDownloadMB, 1},
		{"updates.notice_timeout_sec", c.Updates.NoticeTimeoutSec, 1},
	}
	for _, a := range atLeast {
		if a.val < a.min {
			return a.key + " must be " + pkgman.Strconv_Itoa(a.min) + " or more"
		}
	}

	// Each limit is above zero and holds its default.
	limits := []struct {
		key, defKey string
		limit, def  int
	}{
		{"argman.max_targets_limit", "argman.max_targets", c.Argman.MaxTargetsLimit, c.Argman.MaxTargets},
		{"jobman.max_jobs_limit", "jobman.max_jobs_at_time", c.Jobman.MaxJobsLimit, c.Jobman.MaxJobsAtTime},
		{"conman.max_output_limit_mb", "conman.max_output_mb", c.Conman.MaxOutputLimitMB, c.Conman.MaxOutputMB},
		{"conman.command_timeout_limit_sec", "conman.command_timeout_sec", c.Conman.CommandTimeoutLimitSec, c.Conman.CommandTimeoutSec},
	}
	for _, l := range limits {
		if l.limit < 1 {
			return l.key + " must be 1 or more"
		}
		if l.def > l.limit {
			return l.defKey + " must not be above " + l.key + " (" + pkgman.Strconv_Itoa(l.limit) + ")"
		}
	}

	if p := c.Conman.DefaultPort; p < 1 || p > 65535 {
		return "conman.default_port must be 1 to 65535"
	}

	switch c.Conman.HostKeyPolicy {
	case models.HostKeyAcceptNew, models.HostKeyStrict, models.HostKeyAcceptAll:
	default:
		return "conman.host_key_policy must be accept-new, strict or accept-all"
	}

	if len(c.Conman.ExecShell) == 0 {
		return "conman.exec_shell is empty"
	}
	for _, part := range c.Conman.ExecShell {
		if pkgman.Strings_TrimSpace(part) == "" {
			return "conman.exec_shell has an empty part"
		}
	}

	if !validAppRepo(c.Updates.AppRepo) {
		return "updates.app_repo must be owner/name, for example example/fetchhost"
	}
	if bad := checkHTTPSBase(c.Updates.APIBase); bad != "" {
		return "updates.api_base " + bad
	}
	if bad := checkRepoURL(c.Updates.DB.RepoURL); bad != "" {
		return "updates.db.repo_url " + bad
	}
	if bad := checkBranch(c.Updates.DB.Branch); bad != "" {
		return "updates.db.branch " + bad
	}

	for name, t := range c.Tests {
		switch t.Fail {
		case "", models.TestFailTimeout, models.TestFailUnreachable:
		default:
			return "tests." + name + ".fail must be timeout or unreachable"
		}
		if t.DelaySec < 0 {
			return "tests." + name + ".delay_sec must be 0 or more"
		}
	}
	return ""
}

// checkRepoURL returns what is wrong with a DB repo URL, or "". Only a plain
// HTTPS URL is allowed: no login in it, no query and no fragment.
func checkRepoURL(raw string) string {
	u, err := pkgman.Net_url_Parse(raw)
	switch {
	case err != nil:
		return "is not a valid URL"
	case u.Scheme != "https":
		return "must start with https://"
	case u.Host == "" || u.Path == "" || u.Path == "/":
		return "needs a host and a repo path"
	case u.User != nil:
		return "must not hold a user name or password"
	case u.RawQuery != "" || u.Fragment != "":
		return "must not have a query or fragment"
	}
	return ""
}

// checkHTTPSBase returns what is wrong with an API base URL, or "".
func checkHTTPSBase(raw string) string {
	u, err := pkgman.Net_url_Parse(raw)
	switch {
	case err != nil:
		return "is not a valid URL"
	case u.Scheme != "https":
		return "must start with https://"
	case u.Host == "":
		return "needs a host"
	case u.User != nil:
		return "must not hold a user name or password"
	case u.RawQuery != "" || u.Fragment != "":
		return "must not have a query or fragment"
	}
	return ""
}

// validAppRepo reports whether s is owner/name with GitHub's characters.
func validAppRepo(s string) bool {
	parts := pkgman.Strings_Split(s, "/")
	if len(parts) != 2 {
		return false
	}
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return false
		}
		for _, r := range p {
			ok := r == '-' || r == '_' || r == '.' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
			if !ok {
				return false
			}
		}
	}
	return true
}

// checkBranch returns what is wrong with a branch name, or "".
func checkBranch(name string) string {
	if pkgman.Strings_ContainsAny(name, " \t~^:?*[\\") || pkgman.Strings_Contains(name, "..") ||
		pkgman.Strings_HasPrefix(name, "-") || pkgman.Strings_HasPrefix(name, "/") || pkgman.Strings_HasSuffix(name, "/") {
		return "is not a valid branch name"
	}
	return ""
}

// parseMode reads an octal mode string such as "0700".
func parseMode(s, key string) (pkgman.IO_fs_FileMode, string) {
	n, err := pkgman.Strconv_ParseUint(s, 8, 32)
	if err != nil || len(s) != 4 || s[0] != '0' || n > uint64(pkgman.IO_fs_ModePerm) {
		return 0, key + " must be an octal mode such as 0700"
	}
	return pkgman.IO_fs_FileMode(n), ""
}

func confError(detail string) *models.AppError {
	return models.NewAppError("boot.config_invalid", pkgman.Errors_New(detail)).With("file", confName)
}
