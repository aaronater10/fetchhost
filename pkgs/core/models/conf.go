package models

import (
	"fetchhost/pkgs"
)

// Conf is the app configuration (conf/fetchhost.conf, built into the binary).
type Conf struct {
	General   ConfGeneral         `json:"general"`
	User      ConfUser            `json:"user"`
	Argman    ConfArgman          `json:"argman"`
	Jobman    ConfJobman          `json:"jobman"`
	Conman    ConfConman          `json:"conman"`
	Errman    ConfErrman          `json:"errman"`
	Security  ConfSecurity        `json:"security"`
	Output    ConfOutput          `json:"output"`
	Skeletons ConfSkeletons       `json:"skeletons"`
	Updates   ConfUpdates         `json:"updates"`
	Tests     map[string]ConfTest `json:"tests"` // test host name -> what it answers
}

type ConfGeneral struct {
	DefaultOS         string      `json:"default_os"`
	SupportedDBSchema SchemaRange `json:"supported_db_schema"`
	NavBreakVersions  []string    `json:"nav_break_versions"`
	Files             ConfFiles   `json:"files"`
	Dirs              ConfDirs    `json:"dirs"`
}

// ConfFiles are file names, not paths.
type ConfFiles struct {
	Commands       string `json:"commands"`
	Alias          string `json:"alias"`
	OSLinux        string `json:"os_linux"`
	CustomCommands string `json:"custom_commands"`
	CustomOSLinux  string `json:"custom_os_linux"`
	Log            string `json:"log"`
	UserConf       string `json:"user_conf"`
}

// ConfDirs are folder names. UserDir is under home; the rest are under it,
// except DBDir, which is only used in a development run.
type ConfDirs struct {
	UserDir string `json:"user_dir"`
	Keys    string `json:"keys"`
	Custom  string `json:"custom"`
	State   string `json:"state"`
	Logs    string `json:"logs"`
	DBDir   string `json:"db_dir"`
}

// ConfUser holds the defaults for a new user.conf.
type ConfUser struct {
	TerminalTitle        bool `json:"terminal_title"`
	PasswordVerification bool `json:"password_verification"`
	ConfirmSensitive     bool `json:"confirm_sensitive"`
	StoreKeyPassphrase   bool `json:"store_key_passphrase"`
	ConfirmUpdates       bool `json:"confirm_updates"`
	UpdateNotices        bool `json:"update_notices"`
}

type ConfArgman struct {
	MaxTargets      int `json:"max_targets"`       // most hosts allowed in one run
	MaxTargetsLimit int `json:"max_targets_limit"` // most a user may set in user.conf
}

type ConfJobman struct {
	MaxJobsAtTime int `json:"max_jobs_at_time"`
	MaxJobsLimit  int `json:"max_jobs_limit"` // most a user may set in user.conf
}

type ConfConman struct {
	ConnectTimeoutSec int      `json:"connect_timeout_sec"`
	CommandTimeoutSec int      `json:"command_timeout_sec"`
	HostKeyPolicy     string   `json:"host_key_policy"`
	KnownHosts        string   `json:"known_hosts"`
	ExecShell         []string `json:"exec_shell"`
	RequestPTY        bool     `json:"request_pty"`
	DefaultPort       int      `json:"default_port"`
	MaxOutputMB       int      `json:"max_output_mb"` // most output kept per command

	// Most a user may set in user.conf.
	MaxOutputLimitMB       int `json:"max_output_limit_mb"`
	CommandTimeoutLimitSec int `json:"command_timeout_limit_sec"`
}

// Host key policies.
const (
	HostKeyAcceptNew = "accept-new"
	HostKeyStrict    = "strict"
	HostKeyAcceptAll = "accept-all"
)

// ConfTest is a fake host, for trying the app without a real one.
type ConfTest struct {
	Output   string `json:"output"`    // what every command prints
	Fail     string `json:"fail"`      // "", "timeout" or "unreachable"
	DelaySec int    `json:"delay_sec"` // how long each command takes
}

// Ways a fake host can fail.
const (
	TestFailTimeout     = "timeout"
	TestFailUnreachable = "unreachable"
)

type ConfErrman struct {
	LogRotationMaxMB int    `json:"log_rotation_max_mb"`
	LogRetention     int    `json:"log_retention"`
	DebugEnv         string `json:"debug_env"`
}

type ConfSecurity struct {
	Modes               ConfModes `json:"modes"`
	PasswordVerifyHours int       `json:"password_verify_hours"`
	VerifyHosts         []string  `json:"verify_hosts"`
}

// ConfModes are octal file modes written as strings, e.g. "0700".
type ConfModes struct {
	Dir  string `json:"dir"`
	File string `json:"file"`
	Key  string `json:"key"`
}

type ConfOutput struct {
	JSONIndent        int      `json:"json_indent"`
	CSVInitialColumns []string `json:"csv_initial_columns"`
	FormatsEnabled    []string `json:"formats_enabled"`
}

// ConfUpdates says where updates come from and the limits for app downloads.
type ConfUpdates struct {
	AppRepo           string     `json:"app_repo"` // owner/name on GitHub
	APIBase           string     `json:"api_base"`
	KeepPrevious      int        `json:"keep_previous"` // older versions kept after an upgrade
	ConnectTimeoutSec int        `json:"connect_timeout_sec"`
	HTTPTimeoutSec    int        `json:"http_timeout_sec"` // whole request, download included
	MaxDownloadMB     int        `json:"max_download_mb"`
	NoticeTimeoutSec  int        `json:"notice_timeout_sec"` // the daily look for updates
	DB                ConfDBRepo `json:"db"`
}

// ConfDBRepo is the public DB repo: an HTTPS clone URL and its mainline branch.
type ConfDBRepo struct {
	RepoURL string `json:"repo_url"`
	Branch  string `json:"branch"`
}

type ConfSkeletons struct {
	Response map[string]pkgman.JSON_RawMessage `json:"response"` // format -> field order
}
