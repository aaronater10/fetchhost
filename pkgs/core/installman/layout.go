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

// Prunable lists the versions to clean up once current is the current
// version. It keeps that one and the keep newest versions older than it. The
// running version counts as one of those, and is kept even if it is not.
func (m *Manager) Prunable(current string, keep int) ([]string, *models.AppError) {
	list, err := m.Installed()
	if err != nil {
		return nil, err
	}
	var old []string
	older := 0
	for _, in := range list { // newest first
		if in.Version == current {
			continue
		}
		if compare(in.Version, current) < 0 && older < keep {
			older++
			continue
		}
		if in.Version == m.Running {
			continue
		}
		old = append(old, in.Version)
	}
	return old, nil
}

// CanRemove refuses a version that is not installed, and the current and the
// running one.
func (m *Manager) CanRemove(v string) *models.AppError {
	if err := m.ready(); err != nil {
		return err
	}
	if !validVersion(v) {
		return models.NewAppError("installman.bad_version", nil).With("version", v)
	}
	if v == m.Current() || v == m.Running {
		return models.NewAppError("installman.in_use", nil).With("version", v)
	}
	if !m.isInstalled(v) {
		return models.NewAppError("installman.version_missing", nil).With("version", v)
	}
	return nil
}

// Remove deletes one installed version.
func (m *Manager) Remove(v string) *models.AppError {
	if err := m.CanRemove(v); err != nil {
		return err
	}
	if err := pkgman.OS_RemoveAll(m.appDir(v)); err != nil {
		return models.NewAppError("installman.prune_failed", err).With("version", v)
	}
	return nil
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
