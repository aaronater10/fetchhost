package argman

import (
	"fetchhost/pkgs/core/dbman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// ResolvedItem is a typed command and the DB entry it means.
type ResolvedItem struct {
	models.ActionItem
	Entry dbman.Entry // an alias or a command
}

// SingleInternal returns the internal command when it is the whole action.
// It needs no DB, so commands that repair a broken DB can still run.
func SingleInternal(action models.ParsedAction) (InternalCmd, bool) {
	if len(action.Items) != 1 || action.Items[0].Type != models.ResponseNormal {
		return InternalCmd{}, false
	}
	return FindInternal(action.Items[0].Name)
}

// Resolve looks up every command of an action. Handle SingleInternal first:
// here, internal commands and section names are errors.
func Resolve(db *dbman.DB, action models.ParsedAction) ([]ResolvedItem, *models.AppError) {
	items := make([]ResolvedItem, 0, len(action.Items))
	for _, item := range action.Items {
		entry := Lookup(db, item.Name)
		switch entry.Kind {
		case dbman.AliasKind, dbman.CommandKind:
			items = append(items, ResolvedItem{ActionItem: item, Entry: entry})
		case dbman.Internal, dbman.SectionKind:
			return nil, models.NewAppError("argman.cannot_use_internal", nil).With("item", item.Name)
		default:
			return nil, unknownCommand(item.Name)
		}
	}
	return items, nil
}

// Lookup finds a name in the order internal, alias, command, section. A name
// starting with a capital is tried as typed, then in title case, so both DNS
// and DOCKER (for Docker) are found.
func Lookup(db *dbman.DB, name string) dbman.Entry {
	entry := db.Resolve(name)
	if entry.Kind == dbman.NotFound && name != "" && isUpper(name[0]) {
		if titled := db.Resolve(tools.TitleCase(name)); titled.Kind != dbman.NotFound {
			return titled
		}
	}
	return entry
}
