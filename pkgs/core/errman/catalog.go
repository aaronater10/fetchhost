package errman

import (
	_ "embed"

	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// internalID is the fallback message ID.
const internalID = "errman.internal"

//go:embed assets/errors.json
var catalogJSON []byte

// entry is one message. Msg parts are joined with no separator.
type entry struct {
	Title string   `json:"title"`
	Msg   []string `json:"msg"`
}

// fallback is used if the catalog cannot be read.
var fallback = entry{
	Title: "Internal error",
	Msg:   []string{"Something went wrong inside fetchhost. Run again with FH_DEBUG=1 for details"},
}

var (
	catalogOnce pkgman.Sync_Once
	catalog     map[string]entry
	catalogErr  error
)

func loadCatalog() {
	dec := pkgman.JSON_NewDecoder(pkgman.Bytes_NewReader(catalogJSON))
	dec.DisallowUnknownFields()
	var m map[string]entry
	if err := dec.Decode(&m); err != nil {
		catalogErr = err
		return
	}
	catalog = m
}

// CatalogError returns the catalog load error, if any.
func CatalogError() error {
	catalogOnce.Do(loadCatalog)
	return catalogErr
}

// Lookup returns the raw title and message of an ID.
func Lookup(id string) (title, msg string, ok bool) {
	catalogOnce.Do(loadCatalog)
	e, ok := catalog[id]
	if !ok {
		return "", "", false
	}
	return e.Title, pkgman.Strings_Join(e.Msg, ""), true
}

// Resolve fills an error's empty Title and Msg from the catalog.
func Resolve(e *models.AppError) {
	if e == nil {
		return
	}
	if e.Title != "" && e.Msg != "" {
		return
	}
	title, msg, ok := Lookup(e.ID)
	if !ok {
		std.Debug("unknown message id \"" + e.ID + "\"")
		if title, msg, ok = Lookup(internalID); !ok {
			title, msg = fallback.Title, pkgman.Strings_Join(fallback.Msg, "")
		}
	}
	if e.Title == "" {
		e.Title = fill(e.ID, title, e.Args)
	}
	if e.Msg == "" {
		e.Msg = fill(e.ID, msg, e.Args)
	}
}

// fill replaces {name} placeholders with args, in one pass.
// A missing argument is left as is.
func fill(id, text string, args map[string]string) string {
	var b pkgman.Strings_Builder
	for i := 0; i < len(text); {
		if text[i] == '{' {
			if n := placeholderLen(text[i+1:]); n > 0 {
				name := text[i+1 : i+1+n]
				if v, ok := args[name]; ok {
					b.WriteString(v)
				} else {
					std.Debug("message \"" + id + "\" has no argument \"" + name + "\"")
					b.WriteString(text[i : i+n+2])
				}
				i += n + 2
				continue
			}
		}
		b.WriteByte(text[i])
		i++
	}
	return b.String()
}

// placeholderLen returns the name length of a placeholder, or 0.
func placeholderLen(s string) int {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '}':
			return i
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_':
		default:
			return 0
		}
	}
	return 0
}
