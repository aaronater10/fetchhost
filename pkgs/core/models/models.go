// Package models holds the shared types and small helpers. No I/O.
package models

import (
	"fetchhost/pkgs"
)

// Exit codes.
const (
	ExitOK          = 0
	ExitError       = 1
	ExitInterrupted = 130
)

// DevAppVersion is the version of a development build.
const DevAppVersion = "0.0.0-dev"

////////////////////////////////////////////////////////////////////
// Streams

// Stream is an output stream.
type Stream string

const (
	StreamStdout Stream = "stdout"
	StreamStderr Stream = "stderr"
)

////////////////////////////////////////////////////////////////////
// Response types

// ResponseType is the output format.
type ResponseType int

const (
	ResponseNormal ResponseType = iota
	ResponseRaw
	ResponseJSON
	ResponseYAML
	ResponseCSV
)

var responseTypeNames = [...]string{
	ResponseNormal: "normal",
	ResponseRaw:    "raw",
	ResponseJSON:   "json",
	ResponseYAML:   "yaml",
	ResponseCSV:    "csv",
}

func (r ResponseType) String() string {
	if r < 0 || int(r) >= len(responseTypeNames) {
		return "unknown"
	}
	return responseTypeNames[r]
}

// ParseResponseType reads a lowercase format name.
func ParseResponseType(s string) (ResponseType, bool) {
	for i, name := range responseTypeNames {
		if name == s {
			return ResponseType(i), true
		}
	}
	return ResponseNormal, false
}

////////////////////////////////////////////////////////////////////
// Targets and parsed actions

// Target is one host to run on.
type Target struct {
	Index   int    // input order
	Account string // empty = default account
	Host    string
	Port    int    // 0 = default port
	Raw     string // as typed, so "web=3" for each of its hosts
}

// Label names this one host in output and messages, such as alice@web1:2200.
// The account and port show only when they were typed.
func (t Target) Label() string {
	s := t.Host
	if pkgman.Strings_IndexByte(s, ':') >= 0 {
		s = "[" + s + "]" // IPv6
	}
	if t.Account != "" {
		s = t.Account + "@" + s
	}
	if t.Port != 0 {
		s += ":" + pkgman.Strconv_Itoa(t.Port)
	}
	return s
}

// ActionItem is one typed command.
type ActionItem struct {
	Typed        string // as typed
	Name         string // without the format tag
	Type         ResponseType
	IsGlobalType bool
}

// ParsedAction is the typed action, split into items.
type ParsedAction struct {
	Items []ActionItem
}

////////////////////////////////////////////////////////////////////
// Run plan

// RunItem is one OS command to run. Items with the same Group come from one
// use of a command, sit next to each other, and are shown as one output.
type RunItem struct {
	Group      int
	UserCmd    string // as typed, without the format tag
	RootCmd    string // owning command
	RootOSCmd  string // OS command id, empty for a note
	Command    string // final command text
	Header     string
	Type       ResponseType
	Elevate    bool
	Aggregate  bool // from a parent or alias
	ErrMatch   []string
	TimeoutSec int
	ParentNote string // shown instead of real output, when set
	Custom     bool   // the command text came from a custom DB file
}

// Plan is the ordered commands to run on each target.
type Plan struct {
	ActionRaw      string
	Items          []RunItem
	NeedsElevation bool
	Sensitive      bool
}

////////////////////////////////////////////////////////////////////
// Credentials

// AuthMode is how an account signs in.
type AuthMode string

const (
	AuthPassword AuthMode = "password"
	AuthKey      AuthMode = "key"
	AuthBoth     AuthMode = "both"
)

// ParseAuthMode reads an auth mode.
func ParseAuthMode(s string) (AuthMode, bool) {
	switch m := AuthMode(s); m {
	case AuthPassword, AuthKey, AuthBoth:
		return m, true
	}
	return "", false
}

// SudoMode is how an account uses sudo.
type SudoMode string

const (
	SudoPassword SudoMode = "password"
	SudoNoPasswd SudoMode = "nopasswd"
	SudoNone     SudoMode = "none"
)

// ParseSudoMode reads a sudo mode.
func ParseSudoMode(s string) (SudoMode, bool) {
	switch m := SudoMode(s); m {
	case SudoPassword, SudoNoPasswd, SudoNone:
		return m, true
	}
	return "", false
}

// Credentials are what a target signs in with.
type Credentials struct {
	Account     string
	SSHUsername string
	Password    Secret
	KeyFile     string
	CertFile    string
	Passphrase  Secret
	AuthMode    AuthMode
	Sudo        SudoMode
}

////////////////////////////////////////////////////////////////////
// Results

// HostStatus is how a host run ended.
type HostStatus int

const (
	StatusOK HostStatus = iota
	StatusConnectFailed
	StatusAuthFailed
	StatusHostKeyFailed
	StatusTimeout
	StatusCancelled
	StatusRefused // a command did not pass the danger check
	StatusCrashed // a bug in fetchhost
)

var hostStatusNames = [...]string{
	StatusOK:            "ok",
	StatusConnectFailed: "connect_failed",
	StatusAuthFailed:    "auth_failed",
	StatusHostKeyFailed: "host_key_failed",
	StatusTimeout:       "timeout",
	StatusCancelled:     "cancelled",
	StatusRefused:       "refused",
	StatusCrashed:       "crashed",
}

func (s HostStatus) String() string {
	if s < 0 || int(s) >= len(hostStatusNames) {
		return "unknown"
	}
	return hostStatusNames[s]
}

// ItemResult is the result of one RunItem.
type ItemResult struct {
	Index      int // index in Plan.Items
	Output     string
	ExitCode   int // 0 or 1
	Failed     bool
	FailReason string    // matched text, no output, or "timeout"
	Err        *AppError // set for a timeout, with the message to show
}

// HostResult is the result of a plan on one host.
type HostResult struct {
	Target   Target
	Status   HostStatus
	Items    []ItemResult
	Err      *AppError
	Stream   Stream
	ExitCode int
}

// OutputSegment is text to print and its stream.
type OutputSegment struct {
	Text   string
	Stream Stream
}
