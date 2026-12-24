package pkgman

/*
Package Manager - FetchHost

-> central import management for all standard library and external packages

import the root package name, then declare an exportable variable name to the identifier
with an "_" separating the root package name as exampled (try to get the minimum path depth of the lib):

import "pkg"
var Pkg_FuncSameName = pkg.FuncName

---
var = funcs, vars
const = constants
type = structs
*/

////////////////////////////////////////////////////////////////////
// Imports: Standard Lib
import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"text/template"
	"time"
	"unicode"
)

////////////////////////////////////////////////////////////////////
// Imports: External
import (
	"go.yaml.in/yaml/v3"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/mod/semver"
	"golang.org/x/term"
)

////////////////////////////////////////////////////////////////////
// Declarations: Standard Lib

// bufio
var (
	Bufio_NewReader = bufio.NewReader
)

// bytes
var (
	Bytes_NewReader = bytes.NewReader
)

type (
	Bytes_Buffer = bytes.Buffer
)

// context
var (
	Context_AfterFunc   = context.AfterFunc
	Context_Background  = context.Background
	Context_WithCancel  = context.WithCancel
	Context_WithTimeout = context.WithTimeout

	Context_DeadlineExceeded = context.DeadlineExceeded
)

type (
	Context_Context = context.Context
)

// crypto/aes, crypto/cipher, crypto/rand, crypto/sha256
var (
	Crypto_aes_NewCipher                = aes.NewCipher
	Crypto_cipher_NewGCMWithRandomNonce = cipher.NewGCMWithRandomNonce
	Crypto_rand_Read                    = rand.Read
	Crypto_rand_Text                    = rand.Text
	Crypto_sha256_New                   = sha256.New
	Crypto_sha256_Sum256                = sha256.Sum256
)

type (
	Crypto_cipher_AEAD = cipher.AEAD
)

// embed
type (
	Embed_FS = embed.FS
)

// encoding/base64
var (
	Encoding_base64_StdEncoding = base64.StdEncoding
)

// encoding/hex
var (
	Encoding_hex_EncodeToString = hex.EncodeToString
)

// encoding/json
var (
	JSON_Marshal       = json.Marshal
	JSON_MarshalIndent = json.MarshalIndent
	JSON_NewDecoder    = json.NewDecoder
	JSON_NewEncoder    = json.NewEncoder
	JSON_Unmarshal     = json.Unmarshal
)

type (
	JSON_Decoder            = json.Decoder
	JSON_Delim              = json.Delim
	JSON_RawMessage         = json.RawMessage
	JSON_SyntaxError        = json.SyntaxError
	JSON_UnmarshalTypeError = json.UnmarshalTypeError
)

// errors
var (
	Errors_As  = errors.As
	Errors_Is  = errors.Is
	Errors_New = errors.New
)

// fmt
var (
	Fmt_Errorf   = fmt.Errorf
	Fmt_Fprintf  = fmt.Fprintf
	Fmt_Fprintln = fmt.Fprintln
	Fmt_Println  = fmt.Println
	Fmt_Sprintf  = fmt.Sprintf
)

// io
var (
	IO_Copy    = io.Copy
	IO_EOF     = io.EOF
	IO_ReadAll = io.ReadAll
)

type (
	IO_Writer = io.Writer
)

// io/fs
var (
	IO_fs_ErrExist    = fs.ErrExist
	IO_fs_ErrNotExist = fs.ErrNotExist
)

const (
	IO_fs_ModeCharDevice = fs.ModeCharDevice
	IO_fs_ModePerm       = fs.ModePerm
	IO_fs_ModeSymlink    = fs.ModeSymlink
)

type (
	IO_fs_DirEntry = fs.DirEntry
	IO_fs_FileInfo = fs.FileInfo
	IO_fs_FileMode = fs.FileMode
)

// log/slog
var (
	Log_slog_New       = slog.New
	Log_slog_NewRecord = slog.NewRecord
)

const (
	Log_slog_LevelDebug = slog.LevelDebug
	Log_slog_LevelError = slog.LevelError
	Log_slog_LevelInfo  = slog.LevelInfo
	Log_slog_LevelWarn  = slog.LevelWarn
)

type (
	Log_slog_Attr    = slog.Attr
	Log_slog_Handler = slog.Handler
	Log_slog_Level   = slog.Level
	Log_slog_Logger  = slog.Logger
	Log_slog_Record  = slog.Record
)

// net
var (
	Net_JoinHostPort = net.JoinHostPort
	Net_ParseIP      = net.ParseIP
)

type (
	Net_Addr     = net.Addr
	Net_Dialer   = net.Dialer
	Net_DNSError = net.DNSError
)

// os
var (
	OS_Args        = os.Args
	OS_Chmod       = os.Chmod
	OS_CreateTemp  = os.CreateTemp
	OS_Executable  = os.Executable
	OS_Exit        = os.Exit
	OS_Getenv      = os.Getenv
	OS_Getuid      = os.Getuid
	OS_Open        = os.Open
	OS_Lstat       = os.Lstat
	OS_Mkdir       = os.Mkdir
	OS_MkdirAll    = os.MkdirAll
	OS_OpenFile    = os.OpenFile
	OS_ReadDir     = os.ReadDir
	OS_ReadFile    = os.ReadFile
	OS_Readlink    = os.Readlink
	OS_Remove      = os.Remove
	OS_Rename      = os.Rename
	OS_Stat        = os.Stat
	OS_Stderr      = os.Stderr
	OS_Stdin       = os.Stdin
	OS_Stdout      = os.Stdout
	OS_Symlink     = os.Symlink
	OS_UserHomeDir = os.UserHomeDir
	OS_WriteFile   = os.WriteFile
)

const (
	OS_O_APPEND = os.O_APPEND
	OS_O_CREATE = os.O_CREATE
	OS_O_EXCL   = os.O_EXCL
	OS_O_TRUNC  = os.O_TRUNC
	OS_O_RDWR   = os.O_RDWR
	OS_O_WRONLY = os.O_WRONLY
)

type (
	OS_File = os.File
)

// os/signal
var (
	OS_signal_NotifyContext = signal.NotifyContext
)

// path/filepath
var (
	Path_filepath_Abs          = filepath.Abs
	Path_filepath_Base         = filepath.Base
	Path_filepath_Clean        = filepath.Clean
	Path_filepath_Dir          = filepath.Dir
	Path_filepath_EvalSymlinks = filepath.EvalSymlinks
	Path_filepath_IsAbs        = filepath.IsAbs
	Path_filepath_Join         = filepath.Join
	Path_filepath_Rel          = filepath.Rel
	Path_filepath_SplitList    = filepath.SplitList
	Path_filepath_WalkDir      = filepath.WalkDir
)

const (
	Path_filepath_SeparatorString = string(filepath.Separator)
)

// runtime
const Runtime_GOOS = runtime.GOOS

var (
	Runtime_Caller        = runtime.Caller
	Runtime_Callers       = runtime.Callers
	Runtime_CallersFrames = runtime.CallersFrames
)

type (
	Runtime_Frame = runtime.Frame
)

// runtime/debug
var (
	Runtime_debug_Stack = debug.Stack
)

// sort
var (
	Sort_Slice   = sort.Slice
	Sort_Strings = sort.Strings
)

// strconv
var (
	Strconv_Atoi      = strconv.Atoi
	Strconv_Itoa      = strconv.Itoa
	Strconv_Quote     = strconv.Quote
	Strconv_ParseUint = strconv.ParseUint
)

// strings
var (
	Strings_Contains      = strings.Contains
	Strings_Count         = strings.Count
	Strings_Fields        = strings.Fields
	Strings_HasPrefix     = strings.HasPrefix
	Strings_HasSuffix     = strings.HasSuffix
	Strings_Index         = strings.Index
	Strings_IndexByte     = strings.IndexByte
	Strings_Join          = strings.Join
	Strings_LastIndexByte = strings.LastIndexByte
	Strings_Repeat        = strings.Repeat
	Strings_ReplaceAll    = strings.ReplaceAll
	Strings_Split         = strings.Split
	Strings_ToLower       = strings.ToLower
	Strings_ToUpper       = strings.ToUpper
	Strings_ToValidUTF8   = strings.ToValidUTF8
	Strings_Trim          = strings.Trim
	Strings_TrimLeft      = strings.TrimLeft
	Strings_TrimPrefix    = strings.TrimPrefix
	Strings_TrimRight     = strings.TrimRight
	Strings_TrimSpace     = strings.TrimSpace
	Strings_TrimSuffix    = strings.TrimSuffix
)

type (
	Strings_Builder = strings.Builder
)

// sync
type (
	Sync_WaitGroup = sync.WaitGroup
	Sync_Mutex     = sync.Mutex
	Sync_Once      = sync.Once
)

// syscall
var (
	Syscall_Access = syscall.Access
)

type Syscall_Stat_t = syscall.Stat_t

const (
	Syscall_ECONNREFUSED = syscall.ECONNREFUSED
	Syscall_EMFILE       = syscall.EMFILE
	Syscall_ENFILE       = syscall.ENFILE

	Syscall_SIGINT  = syscall.SIGINT
	Syscall_SIGTERM = syscall.SIGTERM
)

// text/tabwriter
var (
	Text_tabwriter_NewWriter = tabwriter.NewWriter
)

type (
	Text_tabwriter_Writer = tabwriter.Writer
)

// text/template
var (
	Text_template_Must = template.Must
	Text_template_New  = template.New
)

type (
	Text_template_Template = template.Template
)

// time
var (
	Time_After = time.After
	Time_Now   = time.Now
	Time_Since = time.Since
	Time_Sleep = time.Sleep
)

const (
	Time_Hour   = time.Hour
	Time_Second = time.Second
)

type (
	Time_Duration = time.Duration
	Time_Time     = time.Time
)

// unicode
var (
	Unicode_ToLower = unicode.ToLower
)

////////////////////////////////////////////////////////////////////
// Declarations: External

// go.yaml.in/yaml/v3
var (
	YAML_NewDecoder = yaml.NewDecoder
	YAML_NewEncoder = yaml.NewEncoder
)

const (
	YAML_DocumentNode = yaml.DocumentNode
	YAML_MappingNode  = yaml.MappingNode
	YAML_ScalarNode   = yaml.ScalarNode
	YAML_SequenceNode = yaml.SequenceNode
	YAML_FlowStyle    = yaml.FlowStyle
)

type (
	YAML_Node = yaml.Node
)

// golang.org/x/crypto/ssh, golang.org/x/crypto/ssh/knownhosts
var (
	SSH_Dial                          = ssh.Dial
	SSH_InsecureIgnoreHostKey         = ssh.InsecureIgnoreHostKey
	SSH_KeyboardInteractive           = ssh.KeyboardInteractive
	SSH_NewCertSigner                 = ssh.NewCertSigner
	SSH_NewClient                     = ssh.NewClient
	SSH_NewClientConn                 = ssh.NewClientConn
	SSH_ParseAuthorizedKey            = ssh.ParseAuthorizedKey
	SSH_ParsePrivateKey               = ssh.ParsePrivateKey
	SSH_ParsePrivateKeyWithPassphrase = ssh.ParsePrivateKeyWithPassphrase
	SSH_PasswordCallback              = ssh.PasswordCallback
	SSH_PublicKeys                    = ssh.PublicKeys
	SSH_SupportedAlgorithms           = ssh.SupportedAlgorithms
	SSH_knownhosts_Line               = knownhosts.Line
	SSH_knownhosts_New                = knownhosts.New
)

const (
	SSH_UserCert          = ssh.UserCert
	SSH_ECHO              = ssh.ECHO
	SSH_OPOST             = ssh.OPOST
	SSH_KeyAlgoRSA        = ssh.KeyAlgoRSA
	SSH_KeyAlgoRSASHA256  = ssh.KeyAlgoRSASHA256
	SSH_KeyAlgoRSASHA512  = ssh.KeyAlgoRSASHA512
	SSH_CertAlgoRSASHA256 = ssh.CertAlgoRSASHA256v01
	SSH_CertAlgoRSASHA512 = ssh.CertAlgoRSASHA512v01
)

type (
	SSH_AuthMethod              = ssh.AuthMethod
	SSH_Certificate             = ssh.Certificate
	SSH_Client                  = ssh.Client
	SSH_ClientConfig            = ssh.ClientConfig
	SSH_ExitError               = ssh.ExitError
	SSH_HostKeyCallback         = ssh.HostKeyCallback
	SSH_PassphraseMissingError  = ssh.PassphraseMissingError
	SSH_PublicKey               = ssh.PublicKey
	SSH_Signature               = ssh.Signature
	SSH_Signer                  = ssh.Signer
	SSH_TerminalModes           = ssh.TerminalModes
	SSH_knownhosts_KeyError     = knownhosts.KeyError
	SSH_knownhosts_RevokedError = knownhosts.RevokedError
)

// golang.org/x/mod/semver
var (
	Semver_Canonical = semver.Canonical
	Semver_Compare   = semver.Compare
	Semver_IsValid   = semver.IsValid
)

// golang.org/x/term
var (
	Term_GetState     = term.GetState
	Term_ReadPassword = term.ReadPassword
	Term_Restore      = term.Restore
)
