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
	"fmt"
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"io"
	"strconv"
	"unicode"
	"bufio"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"crypto/aes"              
	"crypto/cipher"      
	"crypto/sha256"          
	"encoding/base64"
	"encoding/json"
)

////////////////////////////////////////////////////////////////////
// Imports: External
import (
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"golang.org/x/term"
)


////////////////////////////////////////////////////////////////////
// Declarations: Standard Lib
var (
	Fmt_Println = fmt.Println
	
	OS_Args = os.Args
	OS_ReadFile = os.ReadFile

	IO_ReadAll = io.ReadAll

	Bufio_NewReader = bufio.NewReader
	
	Time_Sleep = time.Sleep
	
	Strings_Trim = strings.Trim

	Strconv_Atoi = strconv.Atoi
	
	Path_Filepath_Join = filepath.Join
	
	Context_WithTimeout = context.WithTimeout

	Net_ParseIP = net.ParseIP
	Net_JoinHostPort = net.JoinHostPort

	Crypto_aes_NewCipher = aes.NewCipher
	Crypto_cipher_NewGCMWithRandomNonce = cipher.NewGCMWithRandomNonce
	Crypto_sha256_Sum256 = sha256.Sum256

	Encoding_Base64_StdEncoding = base64.StdEncoding

	Unicode_ToLower = unicode.ToLower

	JSON_Unmarshal = json.Unmarshal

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

	Term_ReadPassword = term.ReadPassword
	
)

type (
	SSH_ClientConfig = ssh.ClientConfig
)