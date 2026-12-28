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
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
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
	"github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	gitclient "github.com/go-git/go-git/v5/plumbing/transport/client"
	gitserver "github.com/go-git/go-git/v5/plumbing/transport/server"
	"go.yaml.in/yaml/v3"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/mod/semver"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

////////////////////////////////////////////////////////////////////
// Declarations: Standard Lib

// archive/tar
var (
	Archive_tar_NewReader = tar.NewReader
	Archive_tar_NewWriter = tar.NewWriter
)

const (
	Archive_tar_TypeReg     = tar.TypeReg
	Archive_tar_TypeDir     = tar.TypeDir
	Archive_tar_TypeSymlink = tar.TypeSymlink
	Archive_tar_TypeLink    = tar.TypeLink
	Archive_tar_TypeChar    = tar.TypeChar
	Archive_tar_TypeFifo    = tar.TypeFifo
)

type (
	Archive_tar_Header = tar.Header
)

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

// compress/gzip
var (
	Compress_gzip_NewReader = gzip.NewReader
	Compress_gzip_NewWriter = gzip.NewWriter
)

// context
var (
	Context_AfterFunc   = context.AfterFunc
	Context_Background  = context.Background
	Context_WithCancel  = context.WithCancel
	Context_WithTimeout = context.WithTimeout

	Context_Canceled         = context.Canceled
	Context_DeadlineExceeded = context.DeadlineExceeded
)

type (
	Context_CancelFunc = context.CancelFunc
	Context_Context    = context.Context
)

// crypto/aes, crypto/cipher, crypto/rand, crypto/sha256
var (
	Crypto_aes_NewCipher                = aes.NewCipher
	Crypto_cipher_NewGCMWithRandomNonce = cipher.NewGCMWithRandomNonce
	Crypto_rand_Read                    = rand.Read
	Crypto_rand_Reader                  = rand.Reader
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

// crypto/ed25519
var (
	Crypto_ed25519_GenerateKey    = ed25519.GenerateKey
	Crypto_ed25519_NewKeyFromSeed = ed25519.NewKeyFromSeed
	Crypto_ed25519_Sign           = ed25519.Sign
	Crypto_ed25519_Verify         = ed25519.Verify
)

const (
	Crypto_ed25519_PublicKeySize = ed25519.PublicKeySize
	Crypto_ed25519_SignatureSize = ed25519.SignatureSize
)

type (
	Crypto_ed25519_PrivateKey = ed25519.PrivateKey
	Crypto_ed25519_PublicKey  = ed25519.PublicKey
)

// encoding/base64
var (
	Encoding_base64_StdEncoding = base64.StdEncoding
)

// encoding/hex
var (
	Encoding_hex_DecodeString   = hex.DecodeString
	Encoding_hex_EncodeToString = hex.EncodeToString
)

// encoding/pem
var (
	Encoding_pem_EncodeToMemory = pem.EncodeToMemory
)

type Encoding_pem_Block = pem.Block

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

// flag (development tools only)
var (
	Flag_Bool   = flag.Bool
	Flag_Parse  = flag.Parse
	Flag_String = flag.String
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
	IO_Copy        = io.Copy
	IO_EOF         = io.EOF
	IO_LimitReader = io.LimitReader
	IO_ReadAll     = io.ReadAll
)

type (
	IO_Reader = io.Reader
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

// net, net/url
var (
	Net_JoinHostPort = net.JoinHostPort
	Net_ParseIP      = net.ParseIP
	Net_url_Parse    = url.Parse
)

type (
	Net_Addr     = net.Addr
	Net_Dialer   = net.Dialer
	Net_DNSError = net.DNSError
	Net_Error    = net.Error
)

// net/http
var (
	Net_http_NewRequestWithContext = http.NewRequestWithContext
	Net_http_ProxyFromEnvironment  = http.ProxyFromEnvironment
	Net_http_Redirect              = http.Redirect
	Net_http_ErrUseLastResponse    = http.ErrUseLastResponse
)

const (
	Net_http_MethodGet             = http.MethodGet
	Net_http_StatusOK              = http.StatusOK
	Net_http_StatusForbidden       = http.StatusForbidden
	Net_http_StatusNotFound        = http.StatusNotFound
	Net_http_StatusTooManyRequests = http.StatusTooManyRequests
)

type (
	Net_http_Client         = http.Client
	Net_http_Transport      = http.Transport
	Net_http_Request        = http.Request
	Net_http_Response       = http.Response
	Net_http_ResponseWriter = http.ResponseWriter
	Net_http_HandlerFunc    = http.HandlerFunc
	Net_url_Error           = url.Error
)

// os
var (
	OS_Args        = os.Args
	OS_Chmod       = os.Chmod
	OS_Chtimes     = os.Chtimes
	OS_CreateTemp  = os.CreateTemp
	OS_MkdirTemp   = os.MkdirTemp
	OS_Environ     = os.Environ
	OS_Executable  = os.Executable
	OS_Exit        = os.Exit
	OS_Getenv      = os.Getenv
	OS_Getuid      = os.Getuid
	OS_Open        = os.Open
	OS_Lstat       = os.Lstat
	OS_Mkdir       = os.Mkdir
	OS_MkdirAll    = os.MkdirAll
	OS_OpenFile    = os.OpenFile
	OS_Link        = os.Link
	OS_ReadDir     = os.ReadDir
	OS_ReadFile    = os.ReadFile
	OS_Readlink    = os.Readlink
	OS_Remove      = os.Remove
	OS_RemoveAll   = os.RemoveAll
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

// os/exec (runs a freshly installed app once to check it)
var (
	OS_exec_CommandContext = exec.CommandContext
	OS_exec_ErrWaitDelay   = exec.ErrWaitDelay
)

type OS_exec_Cmd = exec.Cmd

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
const (
	Runtime_GOOS   = runtime.GOOS
	Runtime_GOARCH = runtime.GOARCH
)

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
	Strconv_Atoi       = strconv.Atoi
	Strconv_FormatBool = strconv.FormatBool
	Strconv_Itoa       = strconv.Itoa
	Strconv_Quote      = strconv.Quote
	Strconv_Unquote    = strconv.Unquote
	Strconv_ParseUint  = strconv.ParseUint
	Strconv_ParseInt   = strconv.ParseInt
)

// strings
var (
	Strings_Contains      = strings.Contains
	Strings_ContainsAny   = strings.ContainsAny
	Strings_Count         = strings.Count
	Strings_Cut           = strings.Cut
	Strings_CutPrefix     = strings.CutPrefix
	Strings_Fields        = strings.Fields
	Strings_HasPrefix     = strings.HasPrefix
	Strings_HasSuffix     = strings.HasSuffix
	Strings_Index         = strings.Index
	Strings_IndexByte     = strings.IndexByte
	Strings_Join          = strings.Join
	Strings_LastIndexByte = strings.LastIndexByte
	Strings_Repeat        = strings.Repeat
	Strings_ReplaceAll    = strings.ReplaceAll
	Strings_Replace       = strings.Replace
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
	Syscall_Kill   = syscall.Kill
)

type (
	Syscall_Stat_t      = syscall.Stat_t
	Syscall_SysProcAttr = syscall.SysProcAttr
)

const (
	Syscall_ECONNREFUSED = syscall.ECONNREFUSED
	Syscall_EMFILE       = syscall.EMFILE
	Syscall_ENFILE       = syscall.ENFILE

	Syscall_SIGINT  = syscall.SIGINT
	Syscall_SIGTERM = syscall.SIGTERM
	Syscall_SIGKILL = syscall.SIGKILL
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
	Time_Unix  = time.Unix
	Time_Since = time.Since
	Time_Sleep = time.Sleep
)

const (
	Time_Hour        = time.Hour
	Time_Minute      = time.Minute
	Time_Second      = time.Second
	Time_Millisecond = time.Millisecond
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
	SSH_Dial                            = ssh.Dial
	SSH_InsecureIgnoreHostKey           = ssh.InsecureIgnoreHostKey
	SSH_KeyboardInteractive             = ssh.KeyboardInteractive
	SSH_MarshalAuthorizedKey            = ssh.MarshalAuthorizedKey
	SSH_MarshalPrivateKey               = ssh.MarshalPrivateKey
	SSH_MarshalPrivateKeyWithPassphrase = ssh.MarshalPrivateKeyWithPassphrase
	SSH_NewCertSigner                   = ssh.NewCertSigner
	SSH_NewClient                       = ssh.NewClient
	SSH_NewClientConn                   = ssh.NewClientConn
	SSH_NewSignerFromKey                = ssh.NewSignerFromKey
	SSH_ParseAuthorizedKey              = ssh.ParseAuthorizedKey
	SSH_ParsePrivateKey                 = ssh.ParsePrivateKey
	SSH_ParsePrivateKeyWithPassphrase   = ssh.ParsePrivateKeyWithPassphrase
	SSH_PasswordCallback                = ssh.PasswordCallback
	SSH_PublicKeys                      = ssh.PublicKeys
	SSH_SupportedAlgorithms             = ssh.SupportedAlgorithms
	SSH_knownhosts_Line                 = knownhosts.Line
	SSH_knownhosts_New                  = knownhosts.New
)

const (
	SSH_UserCert          = ssh.UserCert
	SSH_CertTimeInfinity  = ssh.CertTimeInfinity
	SSH_HostCert          = ssh.HostCert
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

// github.com/go-git/go-git/v5 (pure Go git, used only for the DB repo)
var (
	Git_PlainCloneContext = git.PlainCloneContext
	Git_PlainInit         = git.PlainInit
	Git_PlainOpen         = git.PlainOpen

	Git_ErrAlreadyUpToDate = git.NoErrAlreadyUpToDate
	Git_ErrRemoteNotFound  = git.ErrRemoteNotFound

	Git_plumbing_NewHash                 = plumbing.NewHash
	Git_plumbing_NewBranchReferenceName  = plumbing.NewBranchReferenceName
	Git_plumbing_NewRemoteReferenceName  = plumbing.NewRemoteReferenceName
	Git_plumbing_NewTagReferenceName     = plumbing.NewTagReferenceName
	Git_plumbing_NewHashReference        = plumbing.NewHashReference
	Git_plumbing_NewSymbolicReference    = plumbing.NewSymbolicReference
	Git_plumbing_ErrReferenceNotFound    = plumbing.ErrReferenceNotFound
	Git_plumbing_ErrObjectNotFound       = plumbing.ErrObjectNotFound
	Git_object_ErrFileNotFound           = object.ErrFileNotFound
	Git_transport_ErrRepositoryNotFound  = transport.ErrRepositoryNotFound
	Git_transport_ErrAuthRequired        = transport.ErrAuthenticationRequired
	Git_transport_ErrEmptyRemote         = transport.ErrEmptyRemoteRepository
	Git_transport_client_InstallProtocol = gitclient.InstallProtocol
	Git_transport_server_DefaultServer   = gitserver.DefaultServer
)

const (
	Git_AllTags   = git.AllTags
	Git_HardReset = git.HardReset
	Git_HEAD      = plumbing.HEAD
)

type (
	Git_Repository       = git.Repository
	Git_CloneOptions     = git.CloneOptions
	Git_FetchOptions     = git.FetchOptions
	Git_CheckoutOptions  = git.CheckoutOptions
	Git_ResetOptions     = git.ResetOptions
	Git_AddOptions       = git.AddOptions
	Git_CommitOptions    = git.CommitOptions
	Git_CreateTagOptions = git.CreateTagOptions

	Git_config_RefSpec      = gitconfig.RefSpec
	Git_config_RemoteConfig = gitconfig.RemoteConfig

	Git_plumbing_Hash          = plumbing.Hash
	Git_plumbing_Reference     = plumbing.Reference
	Git_plumbing_ReferenceName = plumbing.ReferenceName
	Git_object_Commit          = object.Commit
	Git_object_Signature       = object.Signature
)

// golang.org/x/mod/semver
var (
	Semver_Canonical  = semver.Canonical
	Semver_Compare    = semver.Compare
	Semver_IsValid    = semver.IsValid
	Semver_Prerelease = semver.Prerelease
	Semver_Build      = semver.Build
)

// golang.org/x/term
var (
	Term_GetState     = term.GetState
	Term_ReadPassword = term.ReadPassword
	Term_Restore      = term.Restore
)

// golang.org/x/sys/unix (tests open a pseudo-terminal with these)
var (
	Unix_IoctlGetInt        = unix.IoctlGetInt
	Unix_IoctlSetPointerInt = unix.IoctlSetPointerInt
)
