package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/gitman"
	"fetchhost/pkgs/core/installman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// A test world for the app moves: an install root with signed throwaway app
// releases, and a DB folder cloned from a signed local git repo.

type signKey struct {
	pub  string
	priv pkgman.Crypto_ed25519_PrivateKey
}

func newSignKey(t *testing.T) signKey {
	t.Helper()
	pub, priv, err := pkgman.Crypto_ed25519_GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return signKey{pkgman.Encoding_base64_StdEncoding.EncodeToString(pub), priv}
}

func (k signKey) sign(data []byte) string {
	return pkgman.Encoding_base64_StdEncoding.EncodeToString(pkgman.Crypto_ed25519_Sign(k.priv, data)) + "\n"
}

// appScript is a fake app that answers the install check.
func appScript(v string) string {
	return "#!/bin/sh\nif [ \"$" + installman.VersionCheckEnv + "\" = 1 ] && [ \"$1\" = version ]; then\n" +
		"  echo \"fetchhost: " + v + "\"\n  exit 0\nfi\necho run\n"
}

const notBreaking = `{"breaking": false, "note": ""}`

// appRelease is a signed release in the local releases folder.
type appRelease struct {
	version  string
	breaking string // default not breaking
	tamper   bool   // change the archive after signing
}

func (w *world) publish(t *testing.T, r appRelease) {
	t.Helper()
	dir := pkgman.Path_filepath_Join(w.releases, "v"+r.version)
	if err := pkgman.OS_MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var buf pkgman.Bytes_Buffer
	gz := pkgman.Compress_gzip_NewWriter(&buf)
	tw := pkgman.Archive_tar_NewWriter(gz)
	for _, f := range []struct {
		name, data string
		mode       int64
	}{{"fetchhost", appScript(r.version), 0o755}, {"LICENSE", "license\n", 0o644}} {
		tw.WriteHeader(&pkgman.Archive_tar_Header{Name: f.name, Mode: f.mode, Size: int64(len(f.data)), Typeflag: pkgman.Archive_tar_TypeReg})
		tw.Write([]byte(f.data))
	}
	tw.Close()
	gz.Close()
	archive := buf.Bytes()
	name := "fetchhost_" + r.version + "_linux_amd64.tar.gz"
	breaking := r.breaking
	if breaking == "" {
		breaking = notBreaking
	}
	sums := tools.SHA256Hex(archive) + "  " + name + "\n" + tools.SHA256Hex([]byte(breaking)) + "  " + models.AppBreakingFile + "\n"
	if r.tamper {
		archive = append(archive, 'x')
	}
	for file, data := range map[string]string{
		name: string(archive), models.AppSumsFile: sums, models.AppSumsSigFile: w.appKey.sign([]byte(sums)), models.AppBreakingFile: breaking,
	} {
		if err := pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, file), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// installApp puts a version straight into the install root.
func (w *world) installApp(t *testing.T, v string) {
	t.Helper()
	dir := pkgman.Path_filepath_Join(w.apps.Root, "app", v)
	pkgman.OS_MkdirAll(dir, 0o755)
	for name, data := range map[string]string{"fetchhost": appScript(v), "LICENSE": "license\n", models.AppBreakingFile: notBreaking} {
		if err := pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, name), []byte(data), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// installed lists the installed app folders.
func (w *world) installed(t *testing.T) string {
	t.Helper()
	entries, _ := pkgman.OS_ReadDir(pkgman.Path_filepath_Join(w.apps.Root, "app"))
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return pkgman.Strings_Join(names, " ")
}

// The DB repo.

var dbManaged = []string{"fetchhost.fhdb", "alias.fhdb"}

func dbVersion(version, minApp string) map[string]string {
	head := func(kind string) string {
		return "{\"db_schema\": 1, \"min_app_version\": \"" + minApp + "\", \"" + kind + "_db_version\": \"" + version + "\"}\n"
	}
	return map[string]string{"fetchhost.fhdb": head("fetchhost"), "alias.fhdb": head("alias")}
}

var commitTime = pkgman.Time_Unix(1780315200, 0)

// dbRelease commits a signed DB version on main, tagged v<version>.
func (w *world) dbRelease(t *testing.T, version, minApp string) string {
	t.Helper()
	files := dbVersion(version, minApp)
	m := models.DBManifest{ManifestVersion: 1, DBVersion: version, Files: map[string]string{}}
	for _, name := range dbManaged {
		m.Files[name] = tools.SHA256Hex([]byte(files[name]))
	}
	data, _ := pkgman.JSON_MarshalIndent(m, "", "    ")
	files[models.DBManifestFile] = string(data)
	files[models.DBManifestSigFile] = w.dbKey.sign(data)

	wt, err := w.src.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := pkgman.OS_WriteFile(pkgman.Path_filepath_Join(w.srcDir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		wt.Add(name)
	}
	commitTime = commitTime.Add(pkgman.Time_Minute)
	who := &pkgman.Git_object_Signature{Name: "alice", Email: "alice@example.com", When: commitTime}
	h, err := wt.Commit("db "+version, &pkgman.Git_CommitOptions{Author: who, Committer: who})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.src.Storer.SetReference(pkgman.Git_plumbing_NewHashReference(pkgman.Git_plumbing_NewTagReferenceName("v"+version), h)); err != nil {
		t.Fatal(err)
	}
	return h.String()
}

// world is one setup: app 0.1.0 running and current, releases 0.0.9, 0.1.0
// and 0.2.0, and the DB at v0.2.0 of v0.0.9, v0.1.0, v0.2.0.
type world struct {
	appKey, dbKey signKey
	releases      string
	apps          *installman.Manager
	src           *pkgman.Git_Repository
	srcDir        string
	dbDir, state  string
	ask, dbAsk    *scriptAsk
	out           *pkgman.Bytes_Buffer
	in            HandlerInput
}

func newWorld(t *testing.T) *world {
	t.Helper()
	if _, err := pkgman.OS_Stat("/bin/sh"); err != nil {
		t.Skip("needs /bin/sh")
	}
	t.Setenv("HOME", t.TempDir())
	w := &world{appKey: newSignKey(t), dbKey: newSignKey(t), ask: &scriptAsk{}, dbAsk: &scriptAsk{}, out: &pkgman.Bytes_Buffer{}}
	w.releases = pkgman.Path_filepath_Join(t.TempDir(), "releases")
	pkgman.OS_MkdirAll(w.releases, 0o755)
	w.apps = &installman.Manager{Root: t.TempDir(), Running: "0.1.0", Source: installman.LocalReleases{Dir: w.releases},
		Keys: []string{w.appKey.pub}, GOOS: "linux", GOARCH: "amd64", MaxDownload: 1 << 20}
	w.installApp(t, "0.1.0")
	if err := tools.ReplaceSymlink(pkgman.Path_filepath_Join(w.apps.Root, "app", "current"), "0.1.0"); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"0.0.9", "0.1.0", "0.2.0"} {
		w.publish(t, appRelease{version: v})
	}

	w.srcDir = pkgman.Path_filepath_Join(t.TempDir(), "official")
	src, err := pkgman.Git_PlainInit(w.srcDir, false)
	if err != nil {
		t.Fatal(err)
	}
	src.Storer.SetReference(pkgman.Git_plumbing_NewSymbolicReference(pkgman.Git_HEAD, pkgman.Git_plumbing_NewBranchReferenceName("main")))
	w.src = src
	for _, v := range []string{"0.0.9", "0.1.0", "0.2.0"} {
		w.dbRelease(t, v, "0.0.1")
	}
	root := t.TempDir()
	w.dbDir, w.state = pkgman.Path_filepath_Join(root, "db"), pkgman.Path_filepath_Join(root, "state")
	if err := w.db("0.1.0").Install(ctx()); err != nil {
		t.Fatal(err)
	}
	w.out.Reset()

	w.in = HandlerInput{
		Ctx: ctx(), AppVersion: "0.1.0", Apps: w.apps, DBRepo: w.db("0.1.0"), DBRepoFor: w.db,
		ConfirmUpdates: true, Ask: w.ask, Out: w.out,
	}
	return w
}

// freshApps starts a new app manager, as a new run does: the release list is
// read once per run.
func (w *world) freshApps() {
	old := w.apps
	w.apps = &installman.Manager{Root: old.Root, Running: old.Running, Source: old.Source, Keys: old.Keys,
		GOOS: old.GOOS, GOARCH: old.GOARCH, MaxDownload: old.MaxDownload}
	w.in.Apps = w.apps
}

// db is a DB manager that checks against app version v.
func (w *world) db(v string) *gitman.Manager {
	return &gitman.Manager{
		Repo: gitman.NewRepo(w.dbDir, "file://"+w.srcDir+"/.git", "main", dbManaged), DBDir: w.dbDir, Managed: dbManaged,
		Keys: []string{w.dbKey.pub}, AppVersion: v, Schema: models.SchemaRange{Min: 1, Max: 1},
		StateDir: w.state, DirMode: 0o700, FileMode: 0o600, CheckRecord: true, Ask: w.dbAsk, Out: w.out,
	}
}

// dbAt names the checked-out DB.
func (w *world) dbAt() string { return w.db("0.1.0").Current() }

// moveDB puts the DB at tag before a test.
func (w *world) moveDB(t *testing.T, tag string) {
	t.Helper()
	if _, err := w.db("0.1.0").Switch(ctx(), tag); err != nil {
		t.Fatal(err)
	}
	w.out.Reset()
}

// short is the short hash of a DB tag.
func (w *world) short(t *testing.T, tag string) string {
	t.Helper()
	ref, err := w.src.Tag(tag)
	if err != nil {
		t.Fatal(err)
	}
	return ref.Hash().String()[:7]
}
