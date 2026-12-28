// Package installman installs, updates, switches and rolls back the app
// itself. Each version lives in its own folder under <root>/app, and
// <root>/app/current points at the one in use. The DB folder and the user
// folder are never touched here.
package installman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// Names inside the install root.
const (
	appDirName  = "app"
	currentName = "current"
	tmpDirName  = "tmp"
	binaryName  = "fetchhost"
	licenseName = "LICENSE"
)

// VersionCheckEnv makes "fetchhost version" print only its version line and
// exit before anything else runs. The install check uses it on a new binary.
const VersionCheckEnv = "FH_VERSION_CHECK"

// Modes of installed files. The app is not secret, so it is readable by all.
const (
	dirMode  pkgman.IO_fs_FileMode = 0o755
	exeMode  pkgman.IO_fs_FileMode = 0o755
	fileMode pkgman.IO_fs_FileMode = 0o644
)

// Installed is one installed app version.
type Installed struct {
	Version string
	Current bool
	Running bool
}

// CurrentProgram is the path that always runs the version in use.
func CurrentProgram(root string) string {
	return pkgman.Path_filepath_Join(root, linkTarget)
}

func (m *Manager) appDir(parts ...string) string {
	return pkgman.Path_filepath_Join(append([]string{m.Root, appDirName}, parts...)...)
}

// ready refuses a development run: it has no install folder to change.
func (m *Manager) ready() *models.AppError {
	if m.Root == "" {
		return models.NewAppError("installman.not_installed", nil)
	}
	return nil
}

// Current is the version app/current points at, or the running version when
// the link is missing or odd.
func (m *Manager) Current() string {
	target, err := pkgman.OS_Readlink(m.appDir(currentName))
	if err != nil || !validVersion(target) {
		return m.Running
	}
	return target
}

// Installed lists the installed versions, newest first by semver.
func (m *Manager) Installed() ([]Installed, *models.AppError) {
	if err := m.ready(); err != nil {
		return nil, err
	}
	entries, err := pkgman.OS_ReadDir(m.appDir())
	if pkgman.Errors_Is(err, pkgman.IO_fs_ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, models.NewAppError("tools.file_read", err).With("path", m.appDir())
	}
	current := m.Current()
	var out []Installed
	for _, e := range entries {
		if !e.IsDir() || !validVersion(e.Name()) || !m.hasBinary(e.Name()) {
			continue
		}
		out = append(out, Installed{Version: e.Name(), Current: e.Name() == current, Running: e.Name() == m.Running})
	}
	pkgman.Sort_Slice(out, func(i, j int) bool { return compare(out[i].Version, out[j].Version) > 0 })
	return out, nil
}

func (m *Manager) isInstalled(v string) bool {
	return validVersion(v) && m.hasBinary(v)
}

func (m *Manager) hasBinary(v string) bool {
	info, err := pkgman.OS_Lstat(m.appDir(v, binaryName))
	return err == nil && info.Mode().IsRegular()
}

// Activate checks that an installed version runs, then points app/current
// at it in one atomic step. The link is relative, so the folder can move.
func (m *Manager) Activate(ctx pkgman.Context_Context, v string) *models.AppError {
	if err := m.ready(); err != nil {
		return err
	}
	if !m.isInstalled(v) {
		return models.NewAppError("installman.not_found", nil).With("version", v)
	}
	if err := smokeTest(ctx, m.appDir(v, binaryName), v); err != nil {
		return err
	}
	if err := tools.ReplaceSymlink(m.appDir(currentName), v); err != nil {
		return models.NewAppError("installman.switch_failed", err).With("version", v)
	}
	return nil
}

// Prune keeps the current version, the running one and the keep newest
// versions older than the current one, and deletes every other installed
// version. It returns what was deleted.
func (m *Manager) Prune(keep int) ([]string, *models.AppError) {
	list, err := m.Installed()
	if err != nil {
		return nil, err
	}
	current := m.Current()
	var removed []string
	older := 0
	for _, in := range list { // newest first
		if in.Version == current || in.Version == m.Running {
			continue
		}
		if compare(in.Version, current) < 0 && older < keep {
			older++
			continue
		}
		if rerr := pkgman.OS_RemoveAll(m.appDir(in.Version)); rerr != nil {
			return removed, models.NewAppError("installman.prune_failed", rerr).With("version", in.Version)
		}
		removed = append(removed, in.Version)
	}
	return removed, nil
}

// validVersion accepts X.Y.Z with an optional pre-release part, no leading
// v and no build part.
func validVersion(v string) bool {
	c := "v" + v
	return v != "" && pkgman.Semver_IsValid(c) && pkgman.Semver_Canonical(c) == c
}

func isStable(v string) bool { return pkgman.Semver_Prerelease("v"+v) == "" }

func compare(a, b string) int { return pkgman.Semver_Compare("v"+a, "v"+b) }

// Normalize turns what the user typed (0.2.0 or v0.2.0) into a version.
func Normalize(spec string) string {
	return pkgman.Strings_TrimPrefix(pkgman.Strings_TrimSpace(spec), "v")
}
