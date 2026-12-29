// Package gitman keeps the managed DB folder as a git clone of the official
// DB repo and moves it between versions safely. It uses go-git, so no git
// program is needed.
package gitman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

const remoteName = "origin"

// Repo is the go-git DBRepo. The URL and branch come only from the built-in
// conf (or a development override); the user's own git config and
// credentials are never read, and no login is sent.
type Repo struct {
	Dir     string   // the DB folder
	URL     string   // official clone URL
	Branch  string   // mainline branch
	Managed []string // managed DB file names

	r *pkgman.Git_Repository
}

// NewRepo returns a Repo for dir. A file:// URL (development only) is served
// in-process, so even then no git program runs.
func NewRepo(dir, url, branch string, managed []string) *Repo {
	if pkgman.Strings_HasPrefix(url, "file://") {
		pkgman.Git_transport_client_InstallProtocol("file", pkgman.Git_transport_server_DefaultServer)
	}
	return &Repo{Dir: dir, URL: url, Branch: branch, Managed: managed}
}

func (g *Repo) branchRef() pkgman.Git_plumbing_ReferenceName {
	return pkgman.Git_plumbing_NewBranchReferenceName(g.Branch)
}

// open opens the clone and checks that it came from the official repo, so a
// folder cloned from anywhere else is never fetched into or changed.
func (g *Repo) open() *models.AppError {
	if g.r != nil {
		return nil
	}
	if _, err := pkgman.OS_Lstat(g.Dir); err != nil {
		return models.NewAppError("gitman.no_db", nil).With("dir", g.Dir)
	}
	r, err := pkgman.Git_PlainOpen(g.Dir)
	if err != nil {
		return models.NewAppError("gitman.not_clone", err).With("dir", g.Dir)
	}
	rem, err := r.Remote(remoteName)
	if err != nil {
		return models.NewAppError("gitman.wrong_origin", err).With("dir", g.Dir).With("url", g.URL)
	}
	urls := rem.Config().URLs
	if len(urls) != 1 || urls[0] != g.URL {
		return models.NewAppError("gitman.wrong_origin", nil).With("dir", g.Dir).With("url", g.URL)
	}
	g.r = r
	return nil
}

// Ensure clones the repo when the DB folder is missing. The clone goes to a
// temporary folder first and is renamed into place, so a failed download
// leaves nothing behind. Files are not checked out: the caller verifies a
// release first.
func (g *Repo) Ensure(ctx pkgman.Context_Context) (bool, *models.AppError) {
	if _, err := pkgman.OS_Lstat(g.Dir); err == nil {
		return false, nil
	}
	parent := pkgman.Path_filepath_Dir(g.Dir)
	if err := pkgman.OS_MkdirAll(parent, 0o755); err != nil {
		return false, models.NewAppError("gitman.download_failed", err).With("url", g.URL).With("reason", "could not create "+parent)
	}
	tmp := pkgman.Path_filepath_Join(parent, "."+pkgman.Path_filepath_Base(g.Dir)+".tmp-"+pkgman.Crypto_rand_Text()[:8])
	defer pkgman.OS_RemoveAll(tmp)

	_, err := pkgman.Git_PlainCloneContext(ctx, tmp, false, &pkgman.Git_CloneOptions{
		URL:           g.URL,
		RemoteName:    remoteName,
		ReferenceName: g.branchRef(),
		SingleBranch:  true,
		NoCheckout:    true,
		Tags:          pkgman.Git_AllTags,
	})
	if err != nil {
		return false, downloadError(g.URL, err)
	}
	if err := pkgman.OS_Rename(tmp, g.Dir); err != nil {
		return false, models.NewAppError("gitman.download_failed", err).With("url", g.URL).With("reason", "could not move the clone into "+g.Dir)
	}
	return true, nil
}

// Remove deletes the DB folder. Used only when a fresh clone could not be
// made usable, so the next run tries again from scratch.
func (g *Repo) Remove() {
	g.r = nil
	pkgman.OS_RemoveAll(g.Dir)
}

// Fetch gets new mainline commits and every tag.
func (g *Repo) Fetch(ctx pkgman.Context_Context) *models.AppError {
	if err := g.open(); err != nil {
		return err
	}
	b := g.Branch
	err := g.r.FetchContext(ctx, &pkgman.Git_FetchOptions{
		RemoteName: remoteName,
		RefSpecs: []pkgman.Git_config_RefSpec{
			pkgman.Git_config_RefSpec("+refs/heads/" + b + ":refs/remotes/" + remoteName + "/" + b),
			"+refs/tags/*:refs/tags/*",
		},
		Tags:  pkgman.Git_AllTags,
		Force: true,
	})
	if err != nil && !pkgman.Errors_Is(err, pkgman.Git_ErrAlreadyUpToDate) {
		e := downloadError(g.URL, err)
		e.ID = "gitman.fetch_failed"
		return e
	}
	return nil
}

// Tags returns the vX.Y.Z release tags, newest first.
func (g *Repo) Tags() ([]models.DBTag, *models.AppError) {
	if err := g.open(); err != nil {
		return nil, err
	}
	iter, err := g.r.Tags()
	if err != nil {
		return nil, repoError(err)
	}
	var tags []models.DBTag
	err = iter.ForEach(func(ref *pkgman.Git_plumbing_Reference) error {
		name := ref.Name().Short()
		if !IsReleaseTag(name) {
			return nil
		}
		if h, ok := g.peel(ref.Hash()); ok {
			tags = append(tags, models.DBTag{Name: name, Hash: h})
		}
		return nil
	})
	if err != nil {
		return nil, repoError(err)
	}
	pkgman.Sort_Slice(tags, func(i, j int) bool {
		return pkgman.Semver_Compare(tags[i].Name, tags[j].Name) > 0
	})
	return tags, nil
}

// IsReleaseTag reports whether name is a plain vX.Y.Z tag.
func IsReleaseTag(name string) bool {
	return pkgman.Semver_IsValid(name) && pkgman.Semver_Canonical(name) == name &&
		!pkgman.Strings_ContainsAny(name, "-+")
}

// peel turns a tag object or commit hash into the commit hash.
func (g *Repo) peel(h pkgman.Git_plumbing_Hash) (string, bool) {
	if t, err := g.r.TagObject(h); err == nil {
		c, err := t.Commit()
		if err != nil {
			return "", false
		}
		return c.Hash.String(), true
	}
	if _, err := g.r.CommitObject(h); err != nil {
		return "", false
	}
	return h.String(), true
}

// TagsAt returns the release tags on a commit.
func (g *Repo) TagsAt(hash string) ([]string, *models.AppError) {
	tags, err := g.Tags()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, t := range tags {
		if t.Hash == hash {
			out = append(out, t.Name)
		}
	}
	return out, nil
}

func (g *Repo) rev(hash string) (models.DBRev, *models.AppError) {
	tags, err := g.TagsAt(hash)
	if err != nil {
		return models.DBRev{}, err
	}
	return models.DBRev{Hash: hash, Short: hash[:7], Tags: tags}, nil
}

// Head returns the checked-out commit.
func (g *Repo) Head() (models.DBRev, *models.AppError) {
	if err := g.open(); err != nil {
		return models.DBRev{}, err
	}
	ref, err := g.r.Head()
	if err != nil {
		return models.DBRev{}, repoError(err)
	}
	return g.rev(ref.Hash().String())
}

// ResolveRevision finds a commit by release tag, full hash or hash prefix
// (4 characters or more). Branch names and expressions such as HEAD~1 are
// not accepted.
func (g *Repo) ResolveRevision(spec string) (models.DBRev, *models.AppError) {
	if err := g.open(); err != nil {
		return models.DBRev{}, err
	}
	notFound := models.NewAppError("gitman.rev_not_found", nil).With("rev", spec)
	if ref, err := g.r.Reference(pkgman.Git_plumbing_NewTagReferenceName(spec), true); err == nil {
		if h, ok := g.peel(ref.Hash()); ok {
			return g.rev(h)
		}
		return models.DBRev{}, notFound
	}

	prefix := pkgman.Strings_ToLower(spec)
	if len(prefix) < 4 || len(prefix) > 40 || !isHex(prefix) {
		return models.DBRev{}, notFound
	}
	if len(prefix) == 40 {
		if _, err := g.r.CommitObject(pkgman.Git_plumbing_NewHash(prefix)); err != nil {
			return models.DBRev{}, notFound
		}
		return g.rev(prefix)
	}
	iter, err := g.r.CommitObjects()
	if err != nil {
		return models.DBRev{}, repoError(err)
	}
	var found []string
	iter.ForEach(func(c *pkgman.Git_object_Commit) error {
		if h := c.Hash.String(); pkgman.Strings_HasPrefix(h, prefix) {
			found = append(found, h)
		}
		return nil
	})
	switch len(found) {
	case 0:
		return models.DBRev{}, notFound
	case 1:
		return g.rev(found[0])
	}
	return models.DBRev{}, models.NewAppError("gitman.rev_ambiguous", nil).With("rev", spec)
}

func isHex(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// mainlineTip returns the newest fetched mainline commit. It may be a merge
// that is not signed yet.
func (g *Repo) mainlineTip() (string, *models.AppError) {
	if err := g.open(); err != nil {
		return "", err
	}
	ref, err := g.r.Reference(pkgman.Git_plumbing_NewRemoteReferenceName(remoteName, g.Branch), true)
	if err != nil {
		return "", models.NewAppError("gitman.no_mainline", err).With("branch", g.Branch)
	}
	return ref.Hash().String(), nil
}

// NewestRelease returns the newest mainline commit that has a release tag.
func (g *Repo) NewestRelease() (models.DBRev, *models.AppError) {
	tip, err := g.mainlineTip()
	if err != nil {
		return models.DBRev{}, err
	}
	newest, err := g.findRelease(tip, true)
	if err == nil && newest == "" {
		err = models.NewAppError("gitman.no_release", nil)
	}
	if err != nil {
		return models.DBRev{}, err
	}
	return g.rev(newest)
}

// ReleaseBefore returns the newest release that a commit comes after. The
// commit itself does not count.
func (g *Repo) ReleaseBefore(hash string) (models.DBRev, *models.AppError) {
	if err := g.open(); err != nil {
		return models.DBRev{}, err
	}
	older, err := g.findRelease(hash, false)
	if err != nil {
		return models.DBRev{}, err
	}
	if older == "" {
		rev, err := g.rev(hash)
		if err != nil {
			return models.DBRev{}, err
		}
		return models.DBRev{}, models.NewAppError("gitman.no_earlier", nil).With("rev", Label(rev))
	}
	return g.rev(older)
}

// findRelease walks back from a commit to the first one with a release tag,
// or "" when there is none. self says whether the commit itself counts.
func (g *Repo) findRelease(from string, self bool) (string, *models.AppError) {
	released, aerr := g.released()
	if aerr != nil {
		return "", aerr
	}
	found := ""
	err := g.walkBack(from, func(hash string) bool {
		if released[hash] && (self || hash != from) {
			found = hash
		}
		return found == ""
	})
	if err != nil {
		return "", repoError(err)
	}
	return found, nil
}

// released is the set of commits with a release tag.
func (g *Repo) released() (map[string]bool, *models.AppError) {
	tags, err := g.Tags()
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, t := range tags {
		out[t.Hash] = true
	}
	return out, nil
}

// walkBack visits a commit and then its first parents, until visit gives
// false or the history ends.
func (g *Repo) walkBack(from string, visit func(hash string) bool) error {
	h := pkgman.Git_plumbing_NewHash(from)
	for {
		c, err := g.r.CommitObject(h)
		if err != nil {
			return err
		}
		if !visit(h.String()) || len(c.ParentHashes) == 0 {
			return nil
		}
		h = c.ParentHashes[0]
	}
}

// FilesAt reads files from a commit without touching the working folder.
// A file the commit does not have is left out of the map.
func (g *Repo) FilesAt(hash string, names []string) (map[string][]byte, *models.AppError) {
	if err := g.open(); err != nil {
		return nil, err
	}
	c, err := g.r.CommitObject(pkgman.Git_plumbing_NewHash(hash))
	if err != nil {
		return nil, repoError(err)
	}
	tree, err := c.Tree()
	if err != nil {
		return nil, repoError(err)
	}
	out := map[string][]byte{}
	for _, name := range names {
		f, err := tree.File(name)
		if pkgman.Errors_Is(err, pkgman.Git_object_ErrFileNotFound) {
			continue
		}
		if err != nil {
			return nil, repoError(err)
		}
		text, err := f.Contents()
		if err != nil {
			return nil, repoError(err)
		}
		out[name] = []byte(text)
	}
	return out, nil
}

// HeaderAt reads the header of one DB file at a commit.
func (g *Repo) HeaderAt(hash, name string) (models.DBHeader, *models.AppError) {
	files, err := g.FilesAt(hash, []string{name})
	if err != nil {
		return models.DBHeader{}, err
	}
	data, ok := files[name]
	if !ok {
		return models.DBHeader{}, models.NewAppError("gitman.files_missing", nil).With("rev", hash[:7]).With("file", name)
	}
	h, herr := models.ParseDBHeader(data)
	if herr != nil {
		return h, herr.With("file", name).With("field", "header")
	}
	return h, nil
}

// ManifestAt reads the signed manifest of a commit. A commit without both
// files is not signed.
func (g *Repo) ManifestAt(hash string) ([]byte, []byte, *models.AppError) {
	files, err := g.FilesAt(hash, []string{models.DBManifestFile, models.DBManifestSigFile})
	if err != nil {
		return nil, nil, err
	}
	m, ok1 := files[models.DBManifestFile]
	s, ok2 := files[models.DBManifestSigFile]
	if !ok1 || !ok2 {
		return nil, nil, models.NewAppError("gitman.unsigned", nil).With("rev", hash[:7])
	}
	return m, s, nil
}

// Checkout moves the working folder to a commit, overwriting tracked files.
// onMainline moves the mainline branch there and checks it out; otherwise
// HEAD is detached at the commit. Untracked files are left alone.
func (g *Repo) Checkout(hash string, onMainline bool) *models.AppError {
	if err := g.open(); err != nil {
		return err
	}
	w, err := g.r.Worktree()
	if err != nil {
		return repoError(err)
	}
	h := pkgman.Git_plumbing_NewHash(hash)
	opts := &pkgman.Git_CheckoutOptions{Hash: h, Force: true}
	if onMainline {
		if err := g.r.Storer.SetReference(pkgman.Git_plumbing_NewHashReference(g.branchRef(), h)); err != nil {
			return repoError(err)
		}
		opts = &pkgman.Git_CheckoutOptions{Branch: g.branchRef(), Force: true}
	}
	if err := w.Checkout(opts); err != nil {
		return models.NewAppError("gitman.checkout_failed", err).With("rev", hash[:7])
	}
	return nil
}

// Status reports where HEAD is and which managed files differ from it.
func (g *Repo) Status() (models.DBRepoStatus, *models.AppError) {
	var st models.DBRepoStatus
	if err := g.open(); err != nil {
		return st, err
	}
	ref, err := g.r.Head()
	if err != nil {
		return st, repoError(err)
	}
	st.OnMainline = ref.Name() == g.branchRef()
	var aerr *models.AppError
	if st.Head, aerr = g.rev(ref.Hash().String()); aerr != nil {
		return st, aerr
	}
	if st.Newest, aerr = g.NewestRelease(); aerr != nil && aerr.ID != "gitman.no_release" {
		return st, aerr
	}
	if st.Behind, aerr = g.behind(st.Head.Hash); aerr != nil {
		return st, aerr
	}

	if _, err := pkgman.OS_Lstat(pkgman.Path_filepath_Join(g.Dir, ".git", "index")); err != nil {
		st.Fresh = true
		return st, nil
	}
	want, ferr := g.FilesAt(st.Head.Hash, g.Managed)
	if ferr != nil {
		return st, ferr
	}
	for _, name := range g.Managed {
		disk, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(g.Dir, name))
		if err != nil || string(disk) != string(want[name]) {
			st.Edited = append(st.Edited, name)
		}
	}
	return st, nil
}

// behind counts the mainline releases after head. It is -1 when head is not
// found on the mainline.
func (g *Repo) behind(head string) (int, *models.AppError) {
	tip, aerr := g.mainlineTip()
	if aerr != nil {
		return 0, aerr
	}
	released, aerr := g.released()
	if aerr != nil {
		return 0, aerr
	}
	n, found := 0, false
	err := g.walkBack(tip, func(hash string) bool {
		found = hash == head
		if !found && released[hash] {
			n++
		}
		return !found
	})
	if err != nil {
		return 0, repoError(err)
	}
	if !found {
		return -1, nil
	}
	return n, nil
}

func repoError(err error) *models.AppError {
	return models.NewAppError("gitman.repo_error", err)
}

// downloadError says in plain words why the repo could not be reached.
func downloadError(url string, err error) *models.AppError {
	reason, cause := err.Error(), err
	var dns *pkgman.Net_DNSError
	switch {
	case pkgman.Errors_Is(err, pkgman.Context_Canceled):
		reason = "stopped"
	case pkgman.Errors_As(err, &dns):
		reason = "the host \"" + dns.Name + "\" could not be found (no network, or DNS is down)"
	case pkgman.Errors_Is(err, pkgman.Git_transport_ErrRepositoryNotFound):
		reason = "the repository was not found"
	case pkgman.Errors_Is(err, pkgman.Git_transport_ErrAuthRequired):
		reason = "the repository asks for a login, but it must be public"
	case pkgman.Errors_Is(err, pkgman.Git_transport_ErrEmptyRemote):
		reason = "the repository is empty"
	case pkgman.Errors_Is(err, pkgman.Syscall_ECONNREFUSED):
		reason = "the connection was refused"
	default:
		cause = nil // the reason already is the error text
	}
	if reason == "stopped" {
		cause = nil
	}
	return models.NewAppError("gitman.download_failed", cause).With("url", url).With("reason", reason)
}
