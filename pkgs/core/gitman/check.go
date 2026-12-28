package gitman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// Move is a DB command that changes the DB.
type Move int

const (
	MoveUpdate   Move = iota // db-update
	MoveRollback             // db-rollback
	MoveSwitch               // db-switch
)

// Check works out where a DB move would go and checks that commit the way
// the move would: signature, hashes, compatibility with m.AppVersion and the
// whole DB. Nothing changes; only the remote refs may be fetched. Build m
// with the app version the DB has to work with.
func (m *Manager) Check(ctx pkgman.Context_Context, move Move, spec string) (models.DBRev, *models.AppError) {
	st, err := m.Repo.Status()
	if err != nil {
		return models.DBRev{}, err
	}
	if st.Fresh {
		return models.DBRev{}, models.NewAppError("gitman.no_db", nil).With("dir", m.DBDir)
	}
	var rev models.DBRev
	switch move {
	case MoveUpdate:
		if err := m.Repo.Fetch(ctx); err != nil {
			return models.DBRev{}, err
		}
		if rev, err = m.Repo.NewestRelease(); err != nil {
			return models.DBRev{}, err
		}
	case MoveRollback:
		if rev, err = m.Repo.ReleaseBefore(st.Head.Hash); err != nil {
			return models.DBRev{}, err
		}
	case MoveSwitch:
		fetchErr := m.Repo.Fetch(ctx)
		if rev, err = m.Repo.ResolveRevision(pkgman.Strings_TrimSpace(spec)); err != nil {
			if fetchErr != nil {
				return models.DBRev{}, fetchErr
			}
			return models.DBRev{}, err
		}
	}
	if _, _, _, err := m.verify(rev); err != nil {
		return models.DBRev{}, err
	}
	return rev, nil
}

// Current names the checked-out DB, or "" when there is none.
func (m *Manager) Current() string {
	st, err := m.Repo.Status()
	if err != nil || st.Fresh {
		return ""
	}
	return Label(st.Head)
}

// CompatText says whether the checked-out DB works with m.AppVersion. It
// only reads.
func (m *Manager) CompatText() string {
	st, err := m.Repo.Status()
	if err != nil || st.Fresh {
		return "There is no database yet. Run \"fh db-update\" to get one."
	}
	label := Label(st.Head)
	if r := m.Readable(st.Head.Hash); r != "" {
		return "The database " + label + " does not work with fetchhost " + m.AppVersion + " (" + r +
			"). Run \"fh db-list\" to see the versions it can read, then \"fh db-switch <tag>\"."
	}
	return "The database " + label + " works with fetchhost " + m.AppVersion + "."
}

// Newer names the newest release when it is after the checked-out DB. It
// uses the last fetched copy, with no network. A release that db-update
// would refuse is not named, unless a newer app is all it needs.
func (m *Manager) Newer() (models.DBUpdate, bool) {
	st, err := m.Repo.Status()
	if err != nil || st.Fresh || st.Behind < 1 {
		return models.DBUpdate{}, false
	}
	u := models.DBUpdate{Version: shortLabel(st.Newest), Current: shortLabel(st.Head)}
	if _, _, _, err := m.verify(st.Newest); err != nil {
		if err.ID != "gitman.needs_newer" {
			return models.DBUpdate{}, false
		}
		u.NeedsApp = err.Args["needed"]
	}
	return u, true
}

// shortLabel is a commit's newest release tag, or its short hash.
func shortLabel(r models.DBRev) string {
	if len(r.Tags) == 0 {
		return r.Short
	}
	return r.Tags[0]
}
