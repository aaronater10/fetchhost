package argman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

const maxArgs = 2

// RawArgs is the command line as typed.
type RawArgs struct {
	Action    string
	TargetArg string // "" when no target was given
	FromStdin bool   // the target came from stdin
}

// Collect reads the arguments after the program name, and the target from
// stdin when it is piped and no target was typed. For an argman.usage error,
// the caller prints the usage block.
func Collect(args []string, stdin *pkgman.OS_File) (RawArgs, *models.AppError) {
	piped := isPiped(stdin)
	if len(args) == 0 && piped {
		return RawArgs{}, models.NewAppError("argman.stdin_args", nil)
	}
	if len(args) == 0 || len(args) > maxArgs || args[0] == "" {
		return RawArgs{}, usageError()
	}
	for _, a := range args {
		if badDash(a) {
			return RawArgs{}, usageError()
		}
	}

	raw := RawArgs{Action: args[0]}
	typed := len(args) == maxArgs
	if typed {
		raw.TargetArg = args[1]
	}
	// Commands that take no value never wait for stdin.
	if c, ok := FindInternal(NormalizeAction(raw.Action)); ok && c.Args == ArgNone {
		return raw, nil
	}
	if !piped {
		return raw, nil
	}

	data, err := pkgman.IO_ReadAll(stdin)
	if err != nil {
		return RawArgs{}, models.NewAppError("argman.stdin_read", err)
	}
	fromStdin := parseStdin(data)
	if fromStdin == "" {
		return raw, nil
	}
	if typed {
		return RawArgs{}, usageError()
	}
	raw.TargetArg, raw.FromStdin = fromStdin, true
	return raw, nil
}

func usageError() *models.AppError {
	return models.NewAppError("argman.usage", nil)
}

// isPiped reports whether stdin is a pipe or file. A terminal and /dev/null are not.
func isPiped(stdin *pkgman.OS_File) bool {
	if stdin == nil {
		return false
	}
	info, err := stdin.Stat()
	return err == nil && info.Mode()&pkgman.IO_fs_ModeCharDevice == 0
}

// badDash reports whether a has a dash where no argument may have one. There
// are no dashed options. "web=3-" is let through to get a clearer error later.
func badDash(a string) bool {
	if pkgman.Strings_HasPrefix(a, "-") {
		return true
	}
	return pkgman.Strings_HasSuffix(a, "-") &&
		!pkgman.Strings_Contains(a, "=") && !pkgman.Strings_Contains(a, ":")
}

// NormalizeAction lowercases an action, unless it starts with an uppercase
// letter. That makes it a section name, which is kept as typed.
func NormalizeAction(action string) string {
	if action != "" && isUpper(action[0]) {
		return action
	}
	return pkgman.Strings_ToLower(action)
}

// titleCase makes the first letter of each word uppercase and the rest lowercase.
func titleCase(s string) string {
	b := []byte(pkgman.Strings_ToLower(s))
	start := true
	for i, c := range b {
		isLetter := c >= 'a' && c <= 'z'
		if isLetter && start {
			b[i] = c - 'a' + 'A'
		}
		start = !isLetter
	}
	return string(b)
}

func isUpper(c byte) bool {
	return c >= 'A' && c <= 'Z'
}

// parseStdin turns piped text into a comma-separated list. It accepts a JSON
// or YAML list, a JSON or YAML object (its keys are used), or plain text.
func parseStdin(data []byte) string {
	items, ok := jsonItems(data)
	if !ok {
		items, ok = yamlItems(data)
	}
	if !ok {
		text := pkgman.Strings_ReplaceAll(string(data), "\"", "")
		items = []string{pkgman.Strings_ReplaceAll(text, "'", "")}
	}
	var out []string
	for _, item := range items {
		out = append(out, pkgman.Strings_Fields(item)...)
	}
	return pkgman.Strings_Join(out, ",")
}

// jsonItems reads a JSON list of strings, or an object's keys in written order.
func jsonItems(data []byte) ([]string, bool) {
	var list []string
	if err := pkgman.JSON_Unmarshal(data, &list); err == nil {
		return list, list != nil
	}
	var object map[string]pkgman.JSON_RawMessage
	if err := pkgman.JSON_Unmarshal(data, &object); err != nil || object == nil {
		return nil, false
	}
	// The map lost the order, so read the keys again one by one.
	dec := pkgman.JSON_NewDecoder(pkgman.Bytes_NewReader(data))
	if _, err := dec.Token(); err != nil {
		return nil, false
	}
	keys := []string{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, false
		}
		var value pkgman.JSON_RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, false
		}
		name, _ := key.(string)
		keys = append(keys, name)
	}
	return keys, true
}

// yamlItems reads a YAML list of plain values, or a mapping's keys.
func yamlItems(data []byte) ([]string, bool) {
	dec := pkgman.YAML_NewDecoder(pkgman.Bytes_NewReader(data))
	var doc, extra pkgman.YAML_Node
	if err := dec.Decode(&doc); err != nil || doc.Kind != pkgman.YAML_DocumentNode || len(doc.Content) != 1 {
		return nil, false
	}
	// Only the first document would be read, so hosts in a second one would be lost.
	if err := dec.Decode(&extra); !pkgman.Errors_Is(err, pkgman.IO_EOF) {
		return nil, false
	}
	root, step := doc.Content[0], 1
	switch root.Kind {
	case pkgman.YAML_SequenceNode:
		// A lone [fe80::1] is an IPv6 target, not a list.
		if root.Style&pkgman.YAML_FlowStyle != 0 && len(root.Content) == 1 &&
			pkgman.Net_ParseIP(root.Content[0].Value) != nil && pkgman.Strings_Contains(root.Content[0].Value, ":") {
			return nil, false
		}
	case pkgman.YAML_MappingNode:
		step = 2 // keys and values take turns
	default:
		return nil, false
	}
	items := []string{}
	for i := 0; i < len(root.Content); i += step {
		n := root.Content[i]
		if n.Kind != pkgman.YAML_ScalarNode {
			return nil, false
		}
		if n.Tag != "!!null" {
			items = append(items, n.Value)
		}
	}
	return items, true
}
