package gitman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// The managed DB files of the test repos.
var managed = []string{"fetchhost.fhdb", "alias.fhdb"}

// testKey is a throwaway DB signing key.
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

// dbFiles is one DB version: the managed files with their headers.
func dbFiles(version, minApp string, schema int) map[string]string {
	head := func(kind string) string {
		return "{\n    \"db_schema\": " + pkgman.Strconv_Itoa(schema) + ",\n    \"min_app_version\": \"" + minApp +
			"\",\n    \"" + kind + "_db_version\": \"" + version + "\",\n    \"entries\": [\"" + version + "\"]\n}\n"
	}
	return map[string]string{"fetchhost.fhdb": head("fetchhost"), "alias.fhdb": head("alias")}
}

// sign adds the manifest and its signature for files.
func sign(t *testing.T, files map[string]string, version string, key testKey) map[string]string {
	t.Helper()
	m := models.DBManifest{ManifestVersion: 1, DBVersion: version, Files: map[string]string{}}
	for _, name := range managed {
		sum := pkgman.Crypto_sha256_Sum256([]byte(files[name]))
		m.Files[name] = pkgman.Encoding_hex_EncodeToString(sum[:])
	}
	data, err := pkgman.JSON_MarshalIndent(m, "", "    ")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for k, v := range files {
		out[k] = v
	}
	out[models.DBManifestFile] = string(data) + "\n"
	out[models.DBManifestSigFile] = pkgman.Encoding_base64_StdEncoding.EncodeToString(pkgman.Crypto_ed25519_Sign(key.priv, append(data, '\n'))) + "\n"
	return out
}

// source is the stand-in for the official DB repo.
type source struct {
	dir string
	url string
	r   *pkgman.Git_Repository
	key testKey
}

func newSource(t *testing.T, key testKey) *source {
	t.Helper()
	dir := pkgman.Path_filepath_Join(t.TempDir(), "official")
	r, err := pkgman.Git_PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Storer.SetReference(pkgman.Git_plumbing_NewSymbolicReference(pkgman.Git_HEAD, pkgman.Git_plumbing_NewBranchReferenceName("main"))); err != nil {
		t.Fatal(err)
	}
	return &source{dir: dir, url: "file://" + dir + "/.git", r: r, key: key} // as the dev override does
}

var commitTime = pkgman.Time_Unix(1780315200, 0)

// commit makes the repo hold exactly files, commits on main and tags it
// when tag is set. It returns the commit hash.
func (s *source) commit(t *testing.T, files map[string]string, tag string) string {
	t.Helper()
	w, err := s.r.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := pkgman.OS_ReadDir(s.dir)
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		if _, keep := files[e.Name()]; !keep {
			pkgman.OS_Remove(pkgman.Path_filepath_Join(s.dir, e.Name()))
			w.Remove(e.Name())
		}
	}
	for name, data := range files {
		if err := pkgman.OS_WriteFile(pkgman.Path_filepath_Join(s.dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Add(name); err != nil {
			t.Fatal(err)
		}
	}
	commitTime = commitTime.Add(pkgman.Time_Minute)
	who := &pkgman.Git_object_Signature{Name: "alice", Email: "alice@example.com", When: commitTime}
	h, err := w.Commit("db "+tag, &pkgman.Git_CommitOptions{Author: who, Committer: who, AllowEmptyCommits: true})
	if err != nil {
		t.Fatal(err)
	}
	if tag != "" {
		s.tag(t, tag, h.String(), true)
	}
	return h.String()
}

// tag adds a tag, annotated or light.
func (s *source) tag(t *testing.T, name, hash string, annotated bool) {
	t.Helper()
	h := pkgman.Git_plumbing_NewHash(hash)
	var err error
	if annotated {
		who := &pkgman.Git_object_Signature{Name: "alice", Email: "alice@example.com", When: commitTime}
		_, err = s.r.CreateTag(name, h, &pkgman.Git_CreateTagOptions{Tagger: who, Message: "release " + name})
	} else {
		err = s.r.Storer.SetReference(pkgman.Git_plumbing_NewHashReference(pkgman.Git_plumbing_NewTagReferenceName(name), h))
	}
	if err != nil {
		t.Fatal(err)
	}
}

// release commits a good signed DB version with its tag.
func (s *source) release(t *testing.T, version string) string {
	t.Helper()
	return s.commit(t, sign(t, dbFiles(version, "0.1.0", 1), version, s.key), "v"+version)
}

// merge changes the DB files on main and leaves the old manifest, as a merge
// that is not signed yet does.
func (s *source) merge(t *testing.T, version string) string {
	t.Helper()
	files := dbFiles(version, "0.1.0", 1)
	for _, name := range []string{models.DBManifestFile, models.DBManifestSigFile} {
		if data, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(s.dir, name)); err == nil {
			files[name] = string(data)
		}
	}
	return s.commit(t, files, "")
}

// offline makes the source unreachable until the test ends or online is
// called.
func (s *source) offline(t *testing.T) (online func()) {
	t.Helper()
	away := s.dir + ".away"
	if err := pkgman.OS_Rename(s.dir, away); err != nil {
		t.Fatal(err)
	}
	done := false
	online = func() {
		if !done {
			done = true
			pkgman.OS_Rename(away, s.dir)
		}
	}
	t.Cleanup(online)
	return online
}

// fakeAsk answers yes/no questions from a script and records them.
type fakeAsk struct {
	script []string
	asked  []string
}

var errStopped = pkgman.Errors_New("stopped")

func (f *fakeAsk) next(p string) (string, error) {
	f.asked = append(f.asked, p)
	if len(f.script) == 0 {
		return "", errStopped
	}
	a := f.script[0]
	f.script = f.script[1:]
	return a, nil
}

func (f *fakeAsk) AskLine(_ pkgman.Context_Context, p string) (string, error) { return f.next(p) }

func (f *fakeAsk) AskYesNo(_ pkgman.Context_Context, p string) (bool, error) {
	a, err := f.next(p)
	return a == "y", err
}

func (f *fakeAsk) AskSecret(_ pkgman.Context_Context, p string) (models.Secret, error) {
	a, err := f.next(p)
	return models.NewSecret([]byte(a)), err
}

// env is one test setup: a source, a DB folder and a Manager on it.
type env struct {
	src   *source
	m     *Manager
	repo  *Repo
	ask   *fakeAsk
	out   *pkgman.Bytes_Buffer
	root  string
	dbDir string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	key := newKey(t)
	src := newSource(t, key)
	root := t.TempDir()
	e := &env{src: src, root: root, dbDir: pkgman.Path_filepath_Join(root, "db"), ask: &fakeAsk{}, out: &pkgman.Bytes_Buffer{}}
	e.reopen()
	return e
}

// reopen makes a new Repo and Manager on the same folders, as a new run does.
func (e *env) reopen() {
	e.repo = NewRepo(e.dbDir, e.src.url, "main", managed)
	e.m = &Manager{
		Repo: e.repo, DBDir: e.dbDir, Managed: managed, Keys: []string{e.src.key.pub},
		AppVersion: "0.1.0", Schema: models.SchemaRange{Min: 1, Max: 1},
		StateDir: pkgman.Path_filepath_Join(e.root, "state"), DirMode: 0o700, FileMode: 0o600,
		CheckRecord: true, Ask: e.ask, Out: e.out,
	}
}

// answer replaces the rest of the script and clears the record of questions.
func (e *env) answer(script ...string) {
	e.ask.script, e.ask.asked = script, nil
	e.out.Reset()
}

// installed is an env whose DB has been installed at the source's tip.
func (e *env) install(t *testing.T) {
	t.Helper()
	if err := e.m.Install(ctx()); err != nil {
		t.Fatalf("Install: %v", err)
	}
	e.reopen()
	e.out.Reset()
}

func (e *env) file(t *testing.T, name string) string {
	t.Helper()
	data, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(e.dbDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (e *env) head(t *testing.T) models.DBRev {
	t.Helper()
	h, err := e.repo.Head()
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// snapshot lists every file under dir with its contents, to show nothing
// changed.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var b pkgman.Strings_Builder
	pkgman.Path_filepath_WalkDir(dir, func(path string, d pkgman.IO_fs_DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, _ := d.Info()
		b.WriteString(path + " " + info.Mode().String())
		if d.Type().IsRegular() {
			data, _ := pkgman.OS_ReadFile(path)
			b.WriteString(" " + pkgman.Encoding_hex_EncodeToString(data))
		}
		b.WriteString("\n")
		return nil
	})
	return b.String()
}

// workSnapshot is snapshot without the .git folder.
func workSnapshot(t *testing.T, dir string) string {
	t.Helper()
	var keep []string
	for _, line := range pkgman.Strings_Split(snapshot(t, dir), "\n") {
		if !pkgman.Strings_HasPrefix(line, pkgman.Path_filepath_Join(dir, ".git")) {
			keep = append(keep, line)
		}
	}
	return pkgman.Strings_Join(keep, "\n")
}

func ctx() pkgman.Context_Context { return pkgman.Context_Background() }

func wantID(t *testing.T, err *models.AppError, id string) {
	t.Helper()
	if err == nil || err.ID != id {
		t.Fatalf("want error %s, got %v", id, err)
	}
}

// leftovers lists the temporary clone folders next to dir.
func leftovers(dir string) []string {
	var out []string
	entries, _ := pkgman.OS_ReadDir(pkgman.Path_filepath_Dir(dir))
	for _, e := range entries {
		if pkgman.Strings_Contains(e.Name(), ".tmp-") {
			out = append(out, e.Name())
		}
	}
	return out
}

// resetMain moves the source's main branch back to hash.
func (s *source) resetMain(t *testing.T, hash string) {
	t.Helper()
	h := pkgman.Git_plumbing_NewHash(hash)
	if err := s.r.Storer.SetReference(pkgman.Git_plumbing_NewHashReference(pkgman.Git_plumbing_NewBranchReferenceName("main"), h)); err != nil {
		t.Fatal(err)
	}
	w, _ := s.r.Worktree()
	if err := w.Reset(&pkgman.Git_ResetOptions{Commit: h, Mode: pkgman.Git_HardReset}); err != nil {
		t.Fatal(err)
	}
}

// history is a small source: v0.1.0, v0.2.0, v0.3.0 (with an extra tracked
// file), an untagged signed tip, and a tagged side commit off the mainline.
type history struct {
	c1, c2, c3, tip, side string
}

func (e *env) history(t *testing.T) history {
	t.Helper()
	s := e.src
	var h history
	h.c1 = s.release(t, "0.1.0")
	h.c2 = s.commit(t, sign(t, dbFiles("0.2.0", "0.1.0", 1), "0.2.0", s.key), "")
	s.tag(t, "v0.2.0", h.c2, false) // a light tag
	for _, name := range []string{"latest", "v0.2", "v0.2.0-rc.1", "release-1", "0.2.0", "v0.2.0+build"} {
		s.tag(t, name, h.c2, false)
	}
	three := sign(t, dbFiles("0.3.0", "0.1.0", 1), "0.3.0", s.key)
	three["extra.txt"] = "only in 0.3.0\n"
	h.c3 = s.commit(t, three, "v0.3.0")
	h.side = s.commit(t, sign(t, dbFiles("0.9.0", "0.1.0", 1), "0.9.0", s.key), "v0.9.0")
	s.resetMain(t, h.c3)
	h.tip = s.commit(t, sign(t, dbFiles("0.3.1", "0.1.0", 1), "0.3.1", s.key), "")
	return h
}
