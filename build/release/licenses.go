package main

import (
	"fetchhost/pkgs"
)

var licenseLine = pkgman.Strings_Repeat("-", 72) + "\n"

// Licenses gives the license texts of Go and of every module built into the
// app for one target. The texts come from the code that is being built.
func (goBuild) Licenses(t target) (string, error) {
	env, err := goOutput(t, "env", "GOVERSION", "GOROOT")
	if err != nil {
		return "", err
	}
	version, root, _ := pkgman.Strings_Cut(pkgman.Strings_TrimSpace(env), "\n")
	list, err := goOutput(t, "list", "-deps", "-f",
		"{{$dir := .Dir}}{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}\t{{$dir}}{{end}}{{end}}", ".")
	if err != nil {
		return "", err
	}

	const goName = "Go standard library"
	names := []string{}
	roots := map[string]string{}
	used := map[string][]string{} // folders of the packages in use
	for _, line := range pkgman.Strings_Split(list, "\n") {
		parts := pkgman.Strings_Split(line, "\t")
		if len(parts) != 3 {
			continue // a Go or fetchhost package
		}
		if _, ok := roots[parts[0]]; !ok {
			names = append(names, parts[0])
			roots[parts[0]] = parts[1]
		}
		used[parts[0]] = append(used[parts[0]], parts[2])
	}
	pkgman.Sort_Strings(names)

	text, err := licenseTexts(goName+" "+version, root, nil)
	if err != nil {
		return "", err
	}
	all := licenseLine + "Third-party licenses\n\nfetchhost includes the software below. Each part keeps its own license.\n" + text
	for _, name := range names {
		if text, err = licenseTexts(name, roots[name], used[name]); err != nil {
			return "", err
		}
		all += text
	}
	return all, nil
}

// licenseTexts reads the license and notice files of one module: those in its
// own folder, and in the folders down to each used package.
func licenseTexts(name, root string, used []string) (string, error) {
	dirs := map[string]bool{root: true}
	for _, dir := range used {
		for pkgman.Strings_HasPrefix(dir, root+"/") {
			dirs[dir] = true
			dir = pkgman.Path_filepath_Dir(dir)
		}
	}
	sorted := []string{}
	for dir := range dirs {
		sorted = append(sorted, dir)
	}
	pkgman.Sort_Strings(sorted)

	text, found := "\n"+licenseLine+name+"\n"+licenseLine, false
	for _, dir := range sorted {
		files, err := pkgman.OS_ReadDir(dir)
		if err != nil {
			return "", err
		}
		for _, f := range files {
			license, notice := licenseFile(f.Name())
			if !f.Type().IsRegular() || !license && !notice {
				continue
			}
			data, err := pkgman.OS_ReadFile(pkgman.Path_filepath_Join(dir, f.Name()))
			if err != nil {
				return "", err
			}
			found = found || license
			text += "\n" + pkgman.Strings_TrimSpace(string(data)) + "\n"
		}
	}
	if !found {
		return "", pkgman.Errors_New("no license file found for " + name)
	}
	return text, nil
}

// licenseFile tells if a file name is that of a license or of a notice.
func licenseFile(name string) (license, notice bool) {
	name = pkgman.Strings_ToUpper(name)
	if pkgman.Strings_HasSuffix(name, ".GO") {
		return false, false
	}
	license = pkgman.Strings_Contains(name, "LICENSE") || pkgman.Strings_Contains(name, "LICENCE") ||
		pkgman.Strings_HasPrefix(name, "COPYING")
	return license, pkgman.Strings_HasPrefix(name, "NOTICE")
}

// goOutput runs the go command for one target and gives its output.
func goOutput(t target, args ...string) (string, error) {
	cmd := goCommand(t, args...)
	data, err := cmd.Output()
	if err != nil {
		return "", pkgman.Errors_New("go " + args[0] + " failed for " + t.goos + "/" + t.goarch + ": " + err.Error())
	}
	return string(data), nil
}
