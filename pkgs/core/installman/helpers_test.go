package installman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

const (
	testOS   = "linux"
	testArch = "amd64"
)

// needShell skips a test that runs the fake app scripts.
func needShell(t *testing.T) {
	t.Helper()
	if _, err := pkgman.OS_Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
}

// testKey is a throwaway signing key made for one test.
type testKey struct {
	pub  string
	priv pkgman.Crypto_ed25519_PrivateKey
}

func newKey(t *testing.T) testKey {
	t.Helper()
	pub, priv, err := pkgman.Crypto_ed25519_GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{pkgman.Encoding_base64_StdEncoding.EncodeToString(pub), priv}
}

func (k testKey) sign(data []byte) []byte {
	return []byte(pkgman.Encoding_base64_StdEncoding.EncodeToString(pkgman.Crypto_ed25519_Sign(k.priv, data)) + "\n")
}

// appScript is a fake app: "version" with the check variable prints the
// version line, anything else prints something else.
func appScript(version string) string {
	return "#!/bin/sh\n" +
		"if [ \"$" + VersionCheckEnv + "\" = 1 ] && [ \"$1\" = version ]; then\n" +
		"  echo \"fetchhost: " + version + "\"\n  exit 0\nfi\necho \"normal run\"\n"
}

// hangScript never answers, using only shell builtins so killing it closes
// its output.
const hangScript = "#!/bin/sh\nwhile :; do :; done\n"

func writeExe(t *testing.T, path, data string) {
	t.Helper()
	if err := pkgman.OS_WriteFile(path, []byte(data), 0o755); err != nil {
		t.Fatal(err)
	}
	pkgman.OS_Chmod(path, 0o755)
}

// newManager makes a manager on a fresh install root, reading releases from
// a fresh local folder and trusting key.
func newManager(t *testing.T, key testKey) (*Manager, string) {
	t.Helper()
	rel := pkgman.Path_filepath_Join(t.TempDir(), "releases")
	if err := pkgman.OS_Mkdir(rel, 0o755); err != nil {
		t.Fatal(err)
	}
	m := &Manager{
		Root:        t.TempDir(),
		Running:     "0.1.0",
		Source:      LocalReleases{Dir: rel},
		Keys:        []string{key.pub},
		GOOS:        testOS,
		GOARCH:      testArch,
		MaxDownload: 1 << 20,
	}
	return m, rel
}

// install puts version v straight into app/<v>, with a script that reports
// reported, and an optional saved breaking.json.
func install(t *testing.T, m *Manager, v, reported, breaking string) {
	t.Helper()
	dir := m.appDir(v)
	if err := pkgman.OS_MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeExe(t, pkgman.Path_filepath_Join(dir, binaryName), appScript(reported))
	pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, licenseName), []byte("license\n"), 0o644)
	if breaking != "" {
		pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, models.AppBreakingFile), []byte(breaking), 0o644)
	}
}

func setCurrent(t *testing.T, m *Manager, v string) {
	t.Helper()
	if err := tools.ReplaceSymlink(m.appDir(currentName), v); err != nil {
		t.Fatal(err)
	}
}

func readLink(t *testing.T, m *Manager) string {
	t.Helper()
	target, err := pkgman.OS_Readlink(m.appDir(currentName))
	if err != nil {
		t.Fatal(err)
	}
	return target
}

// tarEntry is one file in a test archive.
type tarEntry struct {
	name, data string
	mode       int64
}

func makeTarGz(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf pkgman.Bytes_Buffer
	gz := pkgman.Compress_gzip_NewWriter(&buf)
	tw := pkgman.Archive_tar_NewWriter(gz)
	for _, e := range entries {
		h := &pkgman.Archive_tar_Header{Name: e.name, Mode: e.mode, Size: int64(len(e.data)), Typeflag: pkgman.Archive_tar_TypeReg}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(e.data))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// release describes a test release. The zero value plus a version is a good
// signed release for testOS/testArch.
type release struct {
	version   string
	reported  string     // version the app prints; default version
	script    string     // whole app script; overrides reported
	entries   []tarEntry // archive content; default app and LICENSE
	breaking  string     // breaking.json; default not breaking
	signer    *testKey   // default the manager's key
	badSig    bool       // write a signature that is not base64
	noSig     bool       // leave out SHA256SUMS.sig
	noBreak   bool       // leave breaking.json out of the release
	editSums  bool       // change SHA256SUMS after signing
	editArch  bool       // change the archive after hashing
	editBreak bool       // change breaking.json after hashing
	platform  string     // archive platform; default testOS_testArch
}

// publish writes the release into the local releases folder rel.
func publish(t *testing.T, rel string, key testKey, r release) {
	t.Helper()
	dir := pkgman.Path_filepath_Join(rel, "v"+r.version)
	if err := pkgman.OS_MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		if err := pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script := r.script
	if script == "" {
		reported := r.reported
		if reported == "" {
			reported = r.version
		}
		script = appScript(reported)
	}
	entries := r.entries
	if entries == nil {
		entries = []tarEntry{{binaryName, script, 0o755}, {licenseName, "license\n", 0o644}}
	}
	archive := makeTarGz(t, entries)
	platform := r.platform
	if platform == "" {
		platform = testOS + "_" + testArch
	}
	archiveName := "fetchhost_" + r.version + "_" + platform + ".tar.gz"
	breaking := r.breaking
	if breaking == "" {
		breaking = `{"breaking": false, "note": ""}`
	}
	sums := tools.SHA256Hex(archive) + "  " + archiveName + "\n"
	if !r.noBreak {
		sums += tools.SHA256Hex([]byte(breaking)) + "  " + models.AppBreakingFile + "\n"
	}
	signer := key
	if r.signer != nil {
		signer = *r.signer
	}
	sig := signer.sign([]byte(sums))
	if r.badSig {
		sig = []byte("not a signature\n")
	}
	if r.editSums {
		sums += tools.SHA256Hex([]byte("x")) + "  extra.txt\n"
	}
	if r.editArch {
		archive = append(archive, 'x')
	}
	if r.editBreak {
		breaking = `{"breaking": true, "note": "changed"}`
	}
	write(archiveName, archive)
	write(models.AppSumsFile, []byte(sums))
	if !r.noSig {
		write(models.AppSumsSigFile, sig)
	}
	if !r.noBreak {
		write(models.AppBreakingFile, []byte(breaking))
	}
}

func wantID(t *testing.T, err *models.AppError, id string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error %s, got none", id)
	}
	if err.ID != id {
		t.Fatalf("want error %s, got %s %v (%v)", id, err.ID, err.Args, err.Cause)
	}
}

func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := pkgman.OS_ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

func ctx() pkgman.Context_Context { return pkgman.Context_Background() }
