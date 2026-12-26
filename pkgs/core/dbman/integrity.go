package dbman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// ManagedNames are the DB files that come from the DB repo and are signed.
func ManagedNames(f models.ConfFiles) []string {
	return []string{f.Commands, f.Alias, f.OSLinux}
}

// Integrity returns the check Load runs before reading the managed files: the
// signed record in stateDir must verify with one of keys, and every managed
// file must match it. Custom files are not part of it.
func Integrity(stateDir string, files models.ConfFiles, keys []string) func(dbDir string) *models.AppError {
	managed := ManagedNames(files)
	return func(dbDir string) *models.AppError {
		return tools.CheckDBRecord(stateDir, dbDir, managed, keys)
	}
}

// FilesFrom puts managed file contents keyed by name into Files.
func FilesFrom(names models.ConfFiles, contents map[string][]byte) Files {
	return Files{Commands: contents[names.Commands], Alias: contents[names.Alias], OS: contents[names.OSLinux]}
}

// CustomProblems checks the user's custom files against the given managed
// files before the DB moves to them: each custom file must have the same
// db_schema as its managed file, and no custom name may now be taken by the
// managed DB. A missing custom file has nothing to check.
func CustomProblems(o Options, managed map[string][]byte) []string {
	var problems []string
	pairs := []struct{ custom, base string }{
		{o.Files.CustomCommands, o.Files.Commands},
		{o.Files.CustomOSLinux, o.Files.OSLinux},
	}
	custom := map[string][]byte{}
	for _, p := range pairs {
		data, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(o.CustomDir, p.custom))
		if err != nil {
			if !pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
				problems = append(problems, "\""+p.custom+"\" could not be read")
			}
			continue
		}
		custom[p.custom] = data
		ch, cerr := models.ParseDBHeader(data)
		bh, berr := models.ParseDBHeader(managed[p.base])
		switch {
		case cerr != nil:
			problems = append(problems, "\""+p.custom+"\" has a bad header")
		case berr == nil && ch.Schema != bh.Schema:
			problems = append(problems, "\""+p.custom+"\" has db_schema "+pkgman.Strconv_Itoa(ch.Schema)+
				", but the new \""+p.base+"\" has db_schema "+pkgman.Strconv_Itoa(bh.Schema))
		}
	}
	if len(custom) == 0 {
		return problems
	}

	db, err := build(o, FilesFrom(o.Files, managed))
	if err != nil {
		return problems
	}
	if data, ok := custom[o.Files.CustomCommands]; ok {
		var f struct {
			Sections map[string]struct {
				Commands map[string]pkgman.JSON_RawMessage `json:"commands"`
			} `json:"fetchhost_cmds"`
		}
		if pkgman.JSON_Unmarshal(data, &f) == nil {
			for _, section := range sorted(f.Sections) {
				if db.Resolve(section).Kind != NotFound {
					problems = append(problems, "the custom section \""+section+"\" now has the same name as one in the database")
				}
				for _, name := range sorted(f.Sections[section].Commands) {
					if db.Resolve(name).Kind != NotFound {
						problems = append(problems, "the custom command \""+name+"\" now has the same name as one in the database")
					}
				}
			}
		}
	}
	if data, ok := custom[o.Files.CustomOSLinux]; ok {
		var top map[string]pkgman.JSON_RawMessage
		var ids map[string]pkgman.JSON_RawMessage
		if pkgman.JSON_Unmarshal(data, &top) == nil && pkgman.JSON_Unmarshal(top[o.Platform+"_cmds"], &ids) == nil {
			for _, id := range sorted(ids) {
				if _, taken := db.OSCommand(id); taken {
					problems = append(problems, "the custom OS command \""+id+"\" now has the same name as one in the database")
				}
			}
		}
	}
	return problems
}
