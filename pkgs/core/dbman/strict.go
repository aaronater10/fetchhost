package dbman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// shape lists the keys allowed in a JSON object. keys holds fixed keys,
// each applies to every key of a map. A nil shape accepts any value.
type shape struct {
	keys map[string]*shape
	each *shape
}

func fields(names ...string) *shape {
	s := &shape{keys: make(map[string]*shape, len(names))}
	for _, n := range names {
		s.keys[n] = nil
	}
	return s
}

// fieldError is a problem at a JSON path.
type fieldError struct {
	path, detail string
}

func (e *fieldError) Error() string { return e.detail }

// checkShape walks the JSON and rejects repeated keys at any level and keys
// the shape does not allow. Go's decoder would keep the last repeated key
// and, without a path, would not say where an unknown key is.
func checkShape(data []byte, s *shape) *fieldError {
	dec := pkgman.JSON_NewDecoder(pkgman.Bytes_NewReader(data))
	dec.UseNumber()
	if err := walk(dec, s, ""); err != nil {
		return err
	}
	if _, err := dec.Token(); err != pkgman.IO_EOF {
		return &fieldError{"(file)", "extra data after the end"}
	}
	return nil
}

func walk(dec *pkgman.JSON_Decoder, s *shape, path string) *fieldError {
	tok, err := dec.Token()
	if err != nil {
		return &fieldError{orFile(path), "not valid JSON: " + err.Error()}
	}
	switch tok {
	case pkgman.JSON_Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			kt, err := dec.Token()
			if err != nil {
				return &fieldError{orFile(path), "not valid JSON: " + err.Error()}
			}
			key, _ := kt.(string)
			at := join(path, key)
			if seen[key] {
				return &fieldError{at, "this key appears more than once"}
			}
			seen[key] = true
			var child *shape
			if s != nil {
				switch {
				case s.keys != nil:
					c, ok := s.keys[key]
					if !ok {
						return &fieldError{at, "unknown key"}
					}
					child = c
				case s.each != nil:
					child = s.each
				}
			}
			if err := walk(dec, child, at); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return &fieldError{orFile(path), "not valid JSON: " + err.Error()}
		}
	case pkgman.JSON_Delim('['):
		for i := 0; dec.More(); i++ {
			if err := walk(dec, nil, path+"["+pkgman.Strconv_Itoa(i)+"]"); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return &fieldError{orFile(path), "not valid JSON: " + err.Error()}
		}
	}
	return nil
}

// decodeStrict checks the shape, then decodes into v.
func decodeStrict(data []byte, s *shape, v any) *fieldError {
	if fe := checkShape(data, s); fe != nil {
		return fe
	}
	if err := pkgman.JSON_Unmarshal(data, v); err != nil {
		var te *pkgman.JSON_UnmarshalTypeError
		if pkgman.Errors_As(err, &te) {
			return &fieldError{orFile(te.Field), "must be " + typeName(te.Type.Kind().String())}
		}
		return &fieldError{"(file)", err.Error()}
	}
	return nil
}

// decodeOSFile reads os_<platform>.fhdb, whose keys carry the platform name.
func decodeOSFile(data []byte, platform string, custom bool) (*osFile, *fieldError) {
	var top map[string]pkgman.JSON_RawMessage
	if fe := decodeStrict(data, osFileShape(platform, custom), &top); fe != nil {
		return nil, fe
	}
	f := &osFile{}
	if raw, ok := top[platform+"_db_version"]; ok {
		if err := pkgman.JSON_Unmarshal(raw, &f.Version); err != nil {
			return nil, &fieldError{platform + "_db_version", "must be text"}
		}
	}
	if raw, ok := top[platform+"_cmds"]; ok {
		if err := pkgman.JSON_Unmarshal(raw, &f.Cmds); err != nil {
			var te *pkgman.JSON_UnmarshalTypeError
			field := platform + "_cmds"
			if pkgman.Errors_As(err, &te) && te.Field != "" {
				field = join(field, te.Field)
			}
			return nil, &fieldError{field, "has the wrong type"}
		}
	}
	return f, nil
}

func typeName(kind string) string {
	switch kind {
	case "string":
		return "text"
	case "bool":
		return "true or false"
	case "int":
		return "a whole number"
	case "slice":
		return "a list"
	case "map", "struct", "ptr":
		return "an object"
	}
	return kind
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func orFile(path string) string {
	if path == "" {
		return "(file)"
	}
	return path
}

// invalid builds a dbman.invalid_field error.
func invalid(file, field, detail string) *models.AppError {
	return models.NewAppError("dbman.invalid_field", pkgman.Errors_New(detail)).
		With("file", file).With("field", field)
}

func (e *fieldError) appError(file string) *models.AppError {
	return invalid(file, e.path, e.detail)
}
