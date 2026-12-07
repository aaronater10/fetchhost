package pkgman
/*
Package Manager - FetchHost

-> central import management for all standard library and external packages

import the root package name, then declare an exportable variable name to the identifier
with an "_" separating the root package name as exampled:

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
	"fmt"
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

////////////////////////////////////////////////////////////////////
// Imports: External
import (
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)


////////////////////////////////////////////////////////////////////
// Declarations: Standard Lib
var (
	Fmt_Println = fmt.Println
	
	OS_ReadFile = os.ReadFile
	
	Time_Sleep = time.Sleep
	
	Strings_Trim = strings.Trim
	
	Path_Filepath_Join = filepath.Join
	
	Context_WithTimeout = context.WithTimeout

	Net_ParseIP = net.ParseIP
	Net_JoinHostPort = net.JoinHostPort
	
	Errors_Is = errors.Is

)

const (
	Time_Second = time.Second
)

type (
	Bytes_Buffer = bytes.Buffer
	
	Sync_Mutex = sync.Mutex
)

////////////////////////////////////////////////////////////////////
// Declarations: External
var (
	SSH_Dial = ssh.Dial
	SSH_knownhosts_New = knownhosts.New
	
)

type (
	SSH_ClientConfig = ssh.ClientConfig
)