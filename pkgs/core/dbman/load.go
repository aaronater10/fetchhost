package dbman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// Options says where the DB is and how to judge it.
type Options struct {
	DBDir      string // managed files
	CustomDir  string // custom files
	Files      models.ConfFiles
	Platform   string // general.default_os
	AppVersion string
	Schema     models.SchemaRange
	Internal   []string // reserved internal command names
	LoadCustom bool     // read the custom files (until the acknowledgement exists)

	// Integrity checks the managed files before they are read. Nil skips it.
	Integrity func(dbDir string) *models.AppError
}

// Files holds DB file contents. A nil custom file means it is not there.
type Files struct {
	Commands, Alias, OS      []byte
	CustomCommands, CustomOS []byte
}

// Load reads the DB files from disk, then validates and indexes them.
// Any problem in a managed file, and any custom command that fails the
// danger check, rejects the whole load.
func Load(o Options) (*DB, *models.AppError) {
	if o.Platform != "linux" {
		return nil, models.NewAppError("dbman.platform_unsupported", nil).With("platform", o.Platform)
	}
	if o.Integrity != nil {
		if err := o.Integrity(o.DBDir); err != nil {
			return nil, err
		}
	}
	var f Files
	var err *models.AppError
	if f.Commands, err = readFile(o.DBDir, o.Files.Commands, true); err != nil {
		return nil, err
	}
	if f.Alias, err = readFile(o.DBDir, o.Files.Alias, true); err != nil {
		return nil, err
	}
	if f.OS, err = readFile(o.DBDir, o.Files.OSLinux, true); err != nil {
		return nil, err
	}
	if o.LoadCustom {
		if f.CustomCommands, err = readFile(o.CustomDir, o.Files.CustomCommands, false); err != nil {
			return nil, err
		}
		if f.CustomOS, err = readFile(o.CustomDir, o.Files.CustomOSLinux, false); err != nil {
			return nil, err
		}
	}
	return build(o, f)
}

// Validate checks DB contents without reading from disk, for example a
// commit before it is checked out.
func Validate(o Options, f Files) *models.AppError {
	if o.Platform != "linux" {
		return models.NewAppError("dbman.platform_unsupported", nil).With("platform", o.Platform)
	}
	_, err := build(o, f)
	return err
}

// readFile reads one DB file. A missing custom file is fine and returns nil.
func readFile(dir, name string, required bool) ([]byte, *models.AppError) {
	data, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(dir, name))
	if err == nil {
		return data, nil
	}
	if !required && pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		return nil, nil
	}
	return nil, models.NewAppError("dbman.file_missing", err).With("file", name)
}

// builder holds state while the DB is put together.
type builder struct {
	o     Options
	db    *DB
	names map[string]string // every used name -> where it came from
	paths map[string]string // command name -> its JSON path, for later messages

	errMatch []string // the managed DB's default error matches
}

func build(o Options, f Files) (*DB, *models.AppError) {
	b := &builder{o: o, names: map[string]string{}, paths: map[string]string{}, db: &DB{
		Platform: o.Platform,
		internal: map[string]bool{},
		commands: map[string]*Command{},
		aliases:  map[string]*Alias{},
		sections: map[string]*Section{},
		osByID:   map[string]*OSCmd{},
	}}
	for _, n := range o.Internal {
		b.db.internal[n] = true
		b.names[n] = "internal command"
	}

	if err := b.loadOS(f.OS, o.Files.OSLinux, false); err != nil {
		return nil, err
	}
	if err := b.loadCommands(f.Commands, o.Files.Commands, false); err != nil {
		return nil, err
	}
	if err := b.loadAliases(f.Alias, o.Files.Alias); err != nil {
		return nil, err
	}
	if err := b.checkDeprecated(false); err != nil {
		return nil, err
	}

	if f.CustomOS != nil {
		if err := b.loadOS(f.CustomOS, o.Files.CustomOSLinux, true); err != nil {
			return nil, err
		}
	}
	if f.CustomCommands != nil {
		if err := b.loadCommands(f.CustomCommands, o.Files.CustomCommands, true); err != nil {
			return nil, err
		}
		if err := b.checkDeprecated(true); err != nil {
			return nil, err
		}
	}
	return b.db, nil
}

// header reads a file's header and checks it against the app.
func (b *builder) header(data []byte, file string) (models.DBHeader, *models.AppError) {
	h, err := models.ParseDBHeader(data)
	if err != nil {
		return h, err.With("file", file).With("field", "header")
	}
	ok, tooNew, _, needed := models.CheckCompat(h, b.o.AppVersion, b.o.Schema)
	switch {
	case ok:
		return h, nil
	case tooNew:
		return h, models.NewAppError("dbman.schema_too_new", nil).
			With("needed", needed).With("current", b.o.AppVersion).With("file", file)
	default:
		return h, models.NewAppError("dbman.schema_too_old", nil).With("file", file)
	}
}

// skip records a custom entry or file that was left out.
func (b *builder) skip(name, file string, err *models.AppError) {
	b.db.Warnings = append(b.db.Warnings, models.NewAppError("dbman.custom_skipped", nil).
		With("name", name).With("file", file).With("reason", reasonOf(err)))
}

// reasonOf turns a validation error into a short reason for a warning.
func reasonOf(err *models.AppError) string {
	switch err.ID {
	case "dbman.invalid_field":
		if err.Cause != nil {
			return err.Args["field"] + ": " + err.Cause.Error()
		}
		return "invalid field " + err.Args["field"]
	case "dbman.name_collision":
		return "the name \"" + err.Args["name"] + "\" is already used (" + err.Args["where"] + ")"
	case "dbman.schema_too_new":
		return "it needs fetchhost " + err.Args["needed"] + " or newer"
	case "dbman.schema_too_old":
		return "its db_schema is too old"
	}
	return err.ID
}

// claim reserves a name, or reports who already has it.
func (b *builder) claim(name, where string) *models.AppError {
	if prev, ok := b.names[name]; ok {
		return models.NewAppError("dbman.name_collision", nil).
			With("name", name).With("where", prev+" and "+where)
	}
	b.names[name] = where
	return nil
}

// sorted returns a map's keys A to Z.
func sorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	pkgman.Sort_Strings(keys)
	return keys
}
