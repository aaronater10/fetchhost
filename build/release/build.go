package main

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/installman"
	"fetchhost/pkgs/core/models"
)

const (
	binaryName   = "fetchhost"
	licenseName  = "LICENSE"
	breakingPath = "build/breaking.json" // for the next release
)

type target struct{ goos, goarch string }

var targets = []target{{"linux", "amd64"}, {"linux", "arm64"}, {"darwin", "amd64"}, {"darwin", "arm64"}}

// builder compiles the app, checks a build this machine can run, and gives the
// licenses of the other software in it.
type builder interface {
	Build(version string, t target, path string) error
	Check(version, path string) error
	Licenses(t target) (string, error)
}

// build makes one archive for each target, plus breaking.json, in a new folder.
func build(version, dir string, b builder, out pkgman.IO_Writer) error {
	if !validVersion(version) {
		return pkgman.Errors_New(pkgman.Strconv_Quote(version) + " is not a version such as 0.2.0")
	}
	license, err := pkgman.OS_ReadFile(licenseName)
	if err != nil {
		return err
	}
	info, err := pkgman.OS_ReadFile(breakingPath)
	if err != nil {
		return err
	}
	if _, err := models.ParseBreaking(info); err != nil {
		return err
	}
	work, err := pkgman.OS_MkdirTemp("", "fh-release-")
	if err != nil {
		return err
	}
	defer pkgman.OS_RemoveAll(work)
	if err := pkgman.OS_Mkdir(dir, 0o755); err != nil {
		return err
	}

	checked := false
	for _, t := range targets {
		path := pkgman.Path_filepath_Join(work, t.goos+"-"+t.goarch)
		if err := b.Build(version, t, path); err != nil {
			return err
		}
		if t.goos == pkgman.Runtime_GOOS && t.goarch == pkgman.Runtime_GOARCH {
			if err := b.Check(version, path); err != nil {
				return err
			}
			checked = true
		}
		app, err := pkgman.OS_ReadFile(path)
		if err != nil {
			return err
		}
		others, err := b.Licenses(t)
		if err != nil {
			return err
		}
		name := models.AppArchiveName(version, t.goos, t.goarch)
		data, err := archive(app, []byte(string(license)+"\n"+others))
		if err != nil {
			return err
		}
		if err := pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, name), data, 0o644); err != nil {
			return err
		}
		pkgman.Fmt_Fprintln(out, "built "+name)
	}
	if !checked {
		return pkgman.Errors_New("no build could be checked, because this machine is not one of the targets")
	}
	return pkgman.OS_WriteFile(pkgman.Path_filepath_Join(dir, models.AppBreakingFile), info, 0o644)
}

// archive packs the program and the license file, and nothing else.
func archive(app, license []byte) ([]byte, error) {
	var buf pkgman.Bytes_Buffer
	gz := pkgman.Compress_gzip_NewWriter(&buf)
	tw := pkgman.Archive_tar_NewWriter(gz)
	now := pkgman.Time_Now()
	for _, f := range []struct {
		name string
		mode int64
		data []byte
	}{{binaryName, 0o755, app}, {licenseName, 0o644, license}} {
		h := &pkgman.Archive_tar_Header{Name: f.name, Mode: f.mode, Size: int64(len(f.data)),
			Typeflag: pkgman.Archive_tar_TypeReg, ModTime: now}
		if err := tw.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := tw.Write(f.data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// goBuild builds with the go command.
type goBuild struct{}

// goCommand prepares a go command for one target.
func goCommand(t target, args ...string) *pkgman.OS_exec_Cmd {
	cmd := pkgman.OS_exec_CommandContext(pkgman.Context_Background(), "go", args...)
	cmd.Env = append(pkgman.OS_Environ(), "GOOS="+t.goos, "GOARCH="+t.goarch, "CGO_ENABLED=0")
	cmd.Stderr = pkgman.OS_Stderr
	return cmd
}

func (goBuild) Build(version string, t target, path string) error {
	cmd := goCommand(t, "build", "-trimpath",
		"-ldflags", "-s -w -X main.version="+version+" -X main.release=true", "-o", path, ".")
	if err := cmd.Run(); err != nil {
		return pkgman.Errors_New("the " + t.goos + "/" + t.goarch + " build failed: " + err.Error())
	}
	return nil
}

// Check makes sure both stamps took: the program reports its version and,
// not being installed, refuses to do anything else.
func (goBuild) Check(version, path string) error {
	home, err := pkgman.OS_MkdirTemp("", "fh-release-home-")
	if err != nil {
		return err
	}
	defer pkgman.OS_RemoveAll(home)
	runApp := func(env string, arg string) (string, error) {
		cmd := pkgman.OS_exec_CommandContext(pkgman.Context_Background(), path, arg)
		cmd.Env = []string{"HOME=" + home, env}
		data, err := cmd.CombinedOutput()
		return pkgman.Strings_TrimSpace(string(data)), err
	}
	text, err := runApp(installman.VersionCheckEnv+"=1", "version")
	if err != nil || text != "fetchhost: "+version {
		return pkgman.Errors_New("the build does not report version " + version)
	}
	if text, err = runApp("LC_ALL=C", "db-version"); err == nil || !pkgman.Strings_Contains(text, "not installed yet") {
		return pkgman.Errors_New("the build does not carry the release stamp")
	}
	return nil
}
