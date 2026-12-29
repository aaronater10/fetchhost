package gitman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// Manager runs the DB commands on top of a DBRepo.
type Manager struct {
	Repo       models.DBRepo
	DBDir      string
	Managed    []string // managed DB file names
	Keys       []string // DB signing public keys
	AppVersion string
	Schema     models.SchemaRange

	StateDir string // where the integrity record is kept
	DirMode  pkgman.IO_fs_FileMode
	FileMode pkgman.IO_fs_FileMode

	// CheckRecord is false in a development run, where the DB is not signed.
	CheckRecord bool

	// Validate checks managed DB contents read from git (dbman.Validate).
	Validate func(files map[string][]byte) *models.AppError
	// CustomProblems says what in the user's custom files does not fit
	// these managed files. Nil means nothing to check.
	CustomProblems func(files map[string][]byte) []string

	Ask models.Prompter
	Out pkgman.IO_Writer
}

func (m *Manager) say(lines ...string) {
	if m.Out == nil {
		return
	}
	for _, l := range lines {
		pkgman.Fmt_Fprintln(m.Out, l)
	}
}

// Label names a commit: its tag(s) and short hash.
func Label(r models.DBRev) string {
	if len(r.Tags) == 0 {
		return r.Short
	}
	return pkgman.Strings_Join(r.Tags, ", ") + " (" + r.Short + ")"
}

// Install gets the DB ready on first run: clone, then move to the newest
// release with the usual checks. It does nothing when the DB folder exists. If
// the release cannot be applied, the new clone is removed so the next run tries again.
func (m *Manager) Install(ctx pkgman.Context_Context) *models.AppError {
	m.say("No database yet, so it is downloaded first.")
	cloned, err := m.Repo.Ensure(ctx)
	if err != nil || !cloned {
		return err
	}
	text, err := m.update(ctx)
	if err != nil {
		if r, ok := m.Repo.(interface{ Remove() }); ok {
			r.Remove()
		}
		return err
	}
	m.say(text, "")
	return nil
}

// Update moves the DB to the newest release. It never asks: edited
// managed files are named in a warning and overwritten.
func (m *Manager) Update(ctx pkgman.Context_Context) (string, *models.AppError) {
	cloned, err := m.Repo.Ensure(ctx)
	if err != nil {
		return "", err
	}
	if !cloned {
		if err := m.Repo.Fetch(ctx); err != nil {
			return "", err
		}
	}
	text, err := m.update(ctx)
	if err != nil && cloned {
		if r, ok := m.Repo.(interface{ Remove() }); ok {
			r.Remove()
		}
	}
	return text, err
}

func (m *Manager) update(ctx pkgman.Context_Context) (string, *models.AppError) {
	newest, err := m.Repo.NewestRelease()
	if err != nil {
		return "", err
	}
	st, err := m.Repo.Status()
	if err != nil {
		return "", err
	}
	if !st.Fresh && st.OnMainline && st.Head.Hash == newest.Hash && len(st.Edited) == 0 && m.recordOK() {
		return "The database is up to date: " + Label(newest) + ".", nil
	}
	return m.apply(ctx, st, newest, true, false)
}

// Rollback moves the DB to the release before the current commit.
func (m *Manager) Rollback(ctx pkgman.Context_Context) (string, *models.AppError) {
	st, err := m.Repo.Status()
	if err != nil {
		return "", err
	}
	if st.Fresh {
		return "", models.NewAppError("gitman.no_db", nil).With("dir", m.DBDir)
	}
	older, err := m.Repo.ReleaseBefore(st.Head.Hash)
	if err != nil {
		return "", err
	}
	return m.apply(ctx, st, older, false, true)
}

// Switch moves the DB to a release tag or commit. HEAD is left detached.
func (m *Manager) Switch(ctx pkgman.Context_Context, spec string) (string, *models.AppError) {
	fetchErr := m.Repo.Fetch(ctx)
	rev, err := m.Repo.ResolveRevision(pkgman.Strings_TrimSpace(spec))
	if err != nil {
		if fetchErr != nil {
			return "", fetchErr
		}
		return "", err
	}
	if fetchErr != nil {
		m.say("Could not check for new database versions (" + fetchErr.Args["reason"] + "), so the local copy is used.")
	}
	st, err := m.Repo.Status()
	if err != nil {
		return "", err
	}
	if !st.Fresh && !st.OnMainline && st.Head.Hash == rev.Hash && len(st.Edited) == 0 && m.recordOK() {
		return "The database is already at " + Label(rev) + ".", nil
	}
	return m.apply(ctx, st, rev, false, true)
}

func (m *Manager) recordOK() bool {
	return !m.CheckRecord || tools.CheckDBRecord(m.StateDir, m.DBDir, m.Managed, m.Keys) == nil
}

// apply is the safe way to move the DB to rev. Everything is checked from git
// before the working folder changes, and the current DB stays as it is when a
// check fails. interactive asks before losing edits or breaking custom files.
func (m *Manager) apply(ctx pkgman.Context_Context, st models.DBRepoStatus, rev models.DBRev, onMainline, interactive bool) (string, *models.AppError) {
	files, manifest, sig, err := m.verify(rev)
	if err != nil {
		return "", err
	}

	if len(st.Edited) > 0 {
		m.say("These managed database files were changed on this machine: "+quoteAll(st.Edited)+".",
			"Moving the database overwrites them, and the changes will be lost.")
		if ok, err := m.confirm(ctx, interactive); !ok || err != nil {
			return m.kept(err)
		}
	}
	if m.CustomProblems != nil {
		if problems := m.CustomProblems(files); len(problems) > 0 {
			m.say("Your custom database files do not fit " + Label(rev) + ":")
			for _, p := range problems {
				m.say("  - " + p)
			}
			m.say("Custom files are never changed, but entries that do not fit are skipped.")
			if ok, err := m.confirm(ctx, interactive); !ok || err != nil {
				return m.kept(err)
			}
		}
	}

	backup := tools.BackupDBRecord(m.StateDir)
	if err := m.Repo.Checkout(rev.Hash, onMainline); err != nil {
		if !st.Fresh {
			m.Repo.Checkout(st.Head.Hash, st.OnMainline)
		}
		return "", err
	}
	if werr := tools.WriteDBRecord(m.StateDir, manifest, sig, m.DirMode, m.FileMode); werr != nil {
		rollback := "The database was moved back to " + Label(st.Head) + "."
		if st.Fresh {
			rollback = "Run \"fh db-update\" to try again."
		} else if cerr := m.Repo.Checkout(st.Head.Hash, st.OnMainline); cerr != nil {
			rollback = "Moving it back also failed: run \"fh db-update\"."
		}
		tools.RestoreDBRecord(m.StateDir, backup, m.FileMode)
		return "", models.NewAppError("gitman.record_failed", werr).With("rollback", rollback)
	}

	if st.Fresh {
		return "Downloaded the database: " + Label(rev) + ".", nil
	}
	if st.Head.Hash == rev.Hash {
		return "Restored the database at " + Label(rev) + ".", nil
	}
	return "Moved the database from " + Label(st.Head) + " to " + Label(rev) + ".", nil
}

// confirm asks to go on. Without interactive it goes on without asking.
func (m *Manager) confirm(ctx pkgman.Context_Context, interactive bool) (bool, error) {
	if !interactive {
		return true, nil
	}
	return m.Ask.AskYesNo(ctx, "Continue? (y/n)")
}

func (m *Manager) kept(err error) (string, *models.AppError) {
	if err != nil {
		var e *models.AppError
		if pkgman.Errors_As(err, &e) {
			return "", e
		}
		return "", models.NewAppError("errman.internal", err)
	}
	return KeptText, nil
}

// KeptText is what a DB move says when the user chose not to go on.
const KeptText = "Kept the current database. Nothing was changed."

// verify reads rev's files and manifest from git and checks the signature,
// every hash, each header against this app, and the whole DB. Nothing on
// disk changes.
func (m *Manager) verify(rev models.DBRev) (map[string][]byte, []byte, []byte, *models.AppError) {
	label := Label(rev)
	files, err := m.Repo.FilesAt(rev.Hash, m.Managed)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, name := range m.Managed {
		if _, ok := files[name]; !ok {
			return nil, nil, nil, models.NewAppError("gitman.files_missing", nil).With("rev", label).With("file", name)
		}
	}

	manifest, sig, err := m.Repo.ManifestAt(rev.Hash)
	if err != nil {
		return nil, nil, nil, err.With("rev", label)
	}
	if err := tools.VerifyDetached(m.Keys, manifest, sig); err != nil {
		return nil, nil, nil, models.NewAppError("gitman.signature_bad", nil).With("rev", label)
	}
	mf, err := models.ParseDBManifest(manifest, m.Managed)
	if err != nil {
		return nil, nil, nil, models.NewAppError("gitman.signature_bad", err).With("rev", label)
	}
	for _, name := range m.Managed {
		if tools.SHA256Hex(files[name]) != mf.Files[name] {
			return nil, nil, nil, models.NewAppError("gitman.hash_mismatch", nil).With("rev", label).With("file", name)
		}
	}

	for _, name := range m.Managed {
		h, herr := models.ParseDBHeader(files[name])
		if herr != nil {
			return nil, nil, nil, models.NewAppError("gitman.invalid", nil).With("rev", label).
				With("reason", errman.Text(herr.With("file", name).With("field", "header")))
		}
		if e := m.compat(h, label); e != nil {
			return nil, nil, nil, e
		}
	}
	if m.Validate != nil {
		if verr := m.Validate(files); verr != nil {
			return nil, nil, nil, models.NewAppError("gitman.invalid", nil).With("rev", label).With("reason", errman.Text(verr))
		}
	}
	return files, manifest, sig, nil
}

// compat checks one header against this app. A commit this app cannot read is
// always refused.
func (m *Manager) compat(h models.DBHeader, label string) *models.AppError {
	ok, tooNew, _, needed := models.CheckCompat(h, m.AppVersion, m.Schema)
	switch {
	case ok:
		return nil
	case tooNew:
		return models.NewAppError("gitman.needs_newer", nil).With("rev", label).With("needed", needed).With("current", m.AppVersion)
	}
	return models.NewAppError("gitman.needs_older", nil).With("rev", label).With("current", m.AppVersion)
}

// Readable says whether this app can read the DB at hash: "" when it can,
// otherwise a short reason.
func (m *Manager) Readable(hash string) string {
	for _, name := range m.Managed {
		h, err := m.Repo.HeaderAt(hash, name)
		if err != nil {
			return "has a bad header"
		}
		if e := m.compat(h, ""); e != nil {
			if e.ID == "gitman.needs_newer" {
				return "needs fetchhost >= " + e.Args["needed"]
			}
			return "too old for this fetchhost"
		}
	}
	return ""
}

func quoteAll(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = pkgman.Strconv_Quote(n)
	}
	return pkgman.Strings_Join(out, ", ")
}
