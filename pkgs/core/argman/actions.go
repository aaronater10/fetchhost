package argman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// ParseAction splits a typed action into commands and their output formats.
//
//	json=a,b    every command uses json
//	a,b=json    the same, written at the end
//	json-a,b    only a uses json
func ParseAction(action string) (models.ParsedAction, *models.AppError) {
	var parsed models.ParsedAction
	for _, part := range pkgman.Strings_Split(NormalizeAction(action), ",") {
		if part = pkgman.Strings_TrimSpace(part); part != "" {
			parsed.Items = append(parsed.Items, models.ActionItem{Typed: part})
		}
	}
	if len(parsed.Items) == 0 {
		return parsed, usageError()
	}

	// A format set with "=" is for the whole list. If there are several, the first wins.
	global := models.ResponseNormal
	for i := range parsed.Items {
		item := &parsed.Items[i]
		name, format := cutPrefix(item.Typed, '=')
		if format == models.ResponseNormal && i == len(parsed.Items)-1 {
			name, format = cutSuffix(item.Typed)
		}
		if format == models.ResponseNormal {
			name, item.Type = cutPrefix(item.Typed, '-')
		} else if global == models.ResponseNormal {
			global = format
		}
		if name == "" {
			return parsed, unknownCommand(item.Typed)
		}
		item.Name = name
	}
	if global != models.ResponseNormal {
		for i := range parsed.Items {
			parsed.Items[i].Type, parsed.Items[i].IsGlobalType = global, true
		}
	}
	return parsed, nil
}

// cutPrefix removes a leading format and separator: "json=a" gives "a" and json.
func cutPrefix(s string, sep byte) (string, models.ResponseType) {
	if i := pkgman.Strings_IndexByte(s, sep); i > 0 {
		if format, ok := formatName(s[:i]); ok {
			return s[i+1:], format
		}
	}
	return s, models.ResponseNormal
}

// cutSuffix removes a format at the end: "a=json" gives "a" and json.
func cutSuffix(s string) (string, models.ResponseType) {
	if i := pkgman.Strings_LastIndexByte(s, '='); i >= 0 {
		if format, ok := formatName(s[i+1:]); ok {
			return s[:i], format
		}
	}
	return s, models.ResponseNormal
}

// formatName reads a format a user may type. "normal" is the default, not a typed one.
func formatName(s string) (models.ResponseType, bool) {
	format, ok := models.ParseResponseType(s)
	return format, ok && format != models.ResponseNormal
}

func unknownCommand(name string) *models.AppError {
	return models.NewAppError("argman.cmd_not_exist", nil).With("item", name)
}
