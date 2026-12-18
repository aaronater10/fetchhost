package dbman

// The shapes of the three DB files as written on disk.

// defaultsDef is a defaults block at DB or section level.
type defaultsDef struct {
	Elevate     *bool     `json:"elevate"`
	ErrMatch    *[]string `json:"err_match"`
	ErrMatchAdd []string  `json:"err_match_add"`
	TimeoutSec  *int      `json:"timeout_sec"`
}

type commandFile struct {
	Version  string                 `json:"fetchhost_db_version"`
	Schema   int                    `json:"db_schema"`
	MinApp   string                 `json:"min_app_version"`
	Defaults *defaultsDef           `json:"defaults"`
	Sections map[string]*sectionDef `json:"fetchhost_cmds"`
}

type sectionDef struct {
	Help     string                 `json:"help"`
	Defaults *defaultsDef           `json:"defaults"`
	Parent   *parentDef             `json:"parent"`
	Commands map[string]*commandDef `json:"commands"`
}

type parentDef struct {
	Name string `json:"name"`
	Help string `json:"help"`
}

type commandDef struct {
	Help        string              `json:"help"`
	OSCmd       map[string][]string `json:"os_cmd"`
	Elevate     *bool               `json:"elevate"`
	Sensitive   bool                `json:"sensitive"`
	Hidden      bool                `json:"hidden"`
	Deprecated  string              `json:"deprecated"`
	InParent    *bool               `json:"in_parent"`
	ParentNote  string              `json:"parent_note"`
	ErrMatch    *[]string           `json:"err_match"`
	ErrMatchAdd []string            `json:"err_match_add"`
	TimeoutSec  *int                `json:"timeout_sec"`
	Usage       string              `json:"usage"`
}

type aliasFile struct {
	Version string                    `json:"alias_db_version"`
	Schema  int                       `json:"db_schema"`
	MinApp  string                    `json:"min_app_version"`
	Groups  map[string]*aliasGroupDef `json:"alias_cmds"`
}

// aliasGroupDef is a help heading for aliases, laid out like a section.
type aliasGroupDef struct {
	Help    string               `json:"help"`
	Aliases map[string]*aliasDef `json:"commands"`
}

type aliasDef struct {
	Help       string   `json:"help"`
	Run        []string `json:"run"`
	Hidden     bool     `json:"hidden"`
	Deprecated string   `json:"deprecated"`
	Usage      string   `json:"usage"`
}

// osFile is os_<platform>.fhdb. Its keys depend on the platform, so it is
// read through a map (see decodeOSFile).
type osFile struct {
	Version string
	Cmds    map[string]*osDef
}

type osDef struct {
	Cmd        string `json:"cmd"`
	Header     string `json:"header"`
	Elevate    *bool  `json:"elevate"`
	TimeoutSec *int   `json:"timeout_sec"`
}

// Allowed keys at each level, used by the strict reader.

var defaultsShape = fields("elevate", "err_match", "err_match_add", "timeout_sec")

var commandShape = &shape{keys: map[string]*shape{
	"help": nil, "os_cmd": fields("linux", "windows", "darwin"), "elevate": nil,
	"sensitive": nil, "hidden": nil, "deprecated": nil, "in_parent": nil,
	"parent_note": nil, "err_match": nil, "err_match_add": nil, "timeout_sec": nil,
	"usage": nil,
}}

var sectionShape = &shape{keys: map[string]*shape{
	"help": nil, "defaults": defaultsShape, "parent": fields("name", "help"),
	"commands": {each: commandShape},
}}

func commandFileShape(custom bool) *shape {
	s := &shape{keys: map[string]*shape{
		"fetchhost_db_version": nil, "db_schema": nil, "min_app_version": nil,
		"defaults": defaultsShape, "fetchhost_cmds": {each: sectionShape},
	}}
	if custom {
		s.keys["disclaimer"] = nil
	}
	return s
}

var aliasFileShape = &shape{keys: map[string]*shape{
	"alias_db_version": nil, "db_schema": nil, "min_app_version": nil,
	"alias_cmds": {each: &shape{keys: map[string]*shape{
		"help": nil, "commands": {each: fields("help", "run", "hidden", "deprecated", "usage")},
	}}},
}}

func osFileShape(platform string, custom bool) *shape {
	s := &shape{keys: map[string]*shape{
		platform + "_db_version": nil, "db_schema": nil, "min_app_version": nil,
		platform + "_cmds": {each: fields("cmd", "header", "elevate", "timeout_sec")},
	}}
	if custom {
		s.keys["disclaimer"] = nil
	}
	return s
}
