package installman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// Manager installs and switches app versions in one install root.
type Manager struct {
	Root    string // install root; "" in a development run
	Running string // version of the app that is running

	Source models.ReleaseSource
	Keys   []string // app signing public keys

	GOOS, GOARCH string
	MaxDownload  int64    // most bytes one archive may have
	NavBreak     []string // versions marked breaking in the app conf

	Out pkgman.IO_Writer // progress lines

	releases []models.AppRelease // cached for the run
	listed   bool
}

func (m *Manager) say(line string) {
	if m.Out != nil {
		pkgman.Fmt_Fprintln(m.Out, line)
	}
}

// Ready says whether this run can change the install.
func (m *Manager) Ready() *models.AppError { return m.ready() }

// Releases lists the published releases once per run, newest first.
func (m *Manager) Releases(ctx pkgman.Context_Context) ([]models.AppRelease, *models.AppError) {
	if m.listed {
		return m.releases, nil
	}
	list, err := m.Source.Releases(ctx)
	if err != nil {
		return nil, err
	}
	var out []models.AppRelease
	for _, r := range list {
		if validVersion(r.Version) {
			out = append(out, r)
		}
	}
	pkgman.Sort_Slice(out, func(i, j int) bool { return compare(out[i].Version, out[j].Version) > 0 })
	m.releases, m.listed = out, true
	return out, nil
}

func (m *Manager) release(ctx pkgman.Context_Context, v string) (models.AppRelease, *models.AppError) {
	list, err := m.Releases(ctx)
	if err != nil {
		return models.AppRelease{}, err
	}
	for _, r := range list {
		if r.Version == v {
			return r, nil
		}
	}
	return models.AppRelease{}, models.NewAppError("installman.not_found", nil).With("version", v)
}

// Newest is the newest stable release.
func (m *Manager) Newest(ctx pkgman.Context_Context) (string, *models.AppError) {
	if err := m.ready(); err != nil {
		return "", err
	}
	list, err := m.Releases(ctx)
	if err != nil {
		return "", err
	}
	for _, r := range list {
		if isStable(r.Version) && !r.Prerelease {
			return r.Version, nil
		}
	}
	return "", models.NewAppError("installman.no_releases", nil)
}

// Previous is the next lower version than the current one: an installed one
// if there is any, otherwise the next lower stable release.
func (m *Manager) Previous(ctx pkgman.Context_Context) (string, *models.AppError) {
	installed, err := m.Installed()
	if err != nil {
		return "", err
	}
	current := m.Current()
	for _, in := range installed { // newest first
		if compare(in.Version, current) < 0 {
			return in.Version, nil
		}
	}
	list, err := m.Releases(ctx)
	if err != nil {
		return "", err
	}
	for _, r := range list {
		if compare(r.Version, current) < 0 && isStable(r.Version) && !r.Prerelease {
			return r.Version, nil
		}
	}
	return "", models.NewAppError("installman.no_older", nil).With("version", current)
}

// Find checks that version v exists, installed or published. Pre-releases
// count here, because the user named it.
func (m *Manager) Find(ctx pkgman.Context_Context, spec string) (string, *models.AppError) {
	if err := m.ready(); err != nil {
		return "", err
	}
	v := Normalize(spec)
	if !validVersion(v) {
		return "", models.NewAppError("installman.bad_version", nil).With("version", pkgman.Strings_TrimSpace(spec))
	}
	if m.isInstalled(v) {
		return v, nil
	}
	if _, err := m.release(ctx, v); err != nil {
		return "", err
	}
	return v, nil
}

// Breaking says whether moving to v is marked as breaking. An installed
// version uses the breaking.json saved at install; any other is read from
// its release and checked against the signed list. The app conf list counts
// too. When an installed version's saved file is missing or damaged, it is
// read again from the release and saved; if that fails too, the answer is
// Unknown, with no error.
func (m *Manager) Breaking(ctx pkgman.Context_Context, v string) (models.BreakingInfo, *models.AppError) {
	for _, b := range m.NavBreak {
		if Normalize(b) == v {
			return models.BreakingInfo{Breaking: true, Note: "listed in the app's breaking versions"}, nil
		}
	}
	if !m.isInstalled(v) {
		return m.signedBreaking(ctx, v)
	}
	saved := m.appDir(v, models.AppBreakingFile)
	if data, err := pkgman.OS_ReadFile(saved); err == nil {
		if info, perr := models.ParseBreaking(data); perr == nil {
			return info, nil
		}
	}
	info, err := m.signedBreaking(ctx, v)
	if err != nil {
		return models.BreakingInfo{Unknown: true}, nil
	}
	// Best effort: the checked answer is used even if it cannot be saved.
	if data, jerr := pkgman.JSON_Marshal(info); jerr == nil {
		tools.WriteFileAtomic(saved, data, fileMode)
	}
	return info, nil
}

// signedBreaking reads breaking.json from v's release and checks it against
// the signed list.
func (m *Manager) signedBreaking(ctx pkgman.Context_Context, v string) (models.BreakingInfo, *models.AppError) {
	rel, err := m.release(ctx, v)
	if err != nil {
		return models.BreakingInfo{}, err
	}
	work, err := m.workDir()
	if err != nil {
		return models.BreakingInfo{}, err
	}
	defer pkgman.OS_RemoveAll(work)
	_, info, err := m.signedFiles(ctx, rel, work)
	return info, err
}

// List shows installed and published versions, newest first: which is
// current, which is installed and which is marked breaking. With no network
// it lists the installed ones and says so.
func (m *Manager) List(ctx pkgman.Context_Context) (string, *models.AppError) {
	installed, err := m.Installed()
	if err != nil {
		return "", err
	}
	type row struct {
		version string
		state   []string
	}
	rows := map[string]*row{}
	get := func(v string) *row {
		if rows[v] == nil {
			rows[v] = &row{version: v}
		}
		return rows[v]
	}
	for _, in := range installed {
		r := get(in.Version)
		r.state = append(r.state, "installed")
		if in.Current {
			r.state = append(r.state, "current")
		}
	}

	var note string
	releases, rerr := m.Releases(ctx)
	if rerr != nil {
		note = "Could not check for published versions (" + errman.Text(rerr) + "), so only installed versions are listed."
	}
	for _, rel := range releases {
		r := get(rel.Version)
		if len(r.state) == 0 {
			r.state = append(r.state, "available")
		}
		if rel.Prerelease || !isStable(rel.Version) {
			r.state = append(r.state, "pre-release")
		}
	}

	list := make([]*row, 0, len(rows))
	for _, r := range rows {
		list = append(list, r)
	}
	pkgman.Sort_Slice(list, func(i, j int) bool { return compare(list[i].version, list[j].version) > 0 })

	var b pkgman.Strings_Builder
	if len(list) == 0 {
		b.WriteString("No app versions found.\n")
	} else {
		w := pkgman.Text_tabwriter_NewWriter(&b, 0, 0, 3, ' ', 0)
		pkgman.Fmt_Fprintln(w, "VERSION\tSTATE")
		for _, r := range list {
			state := pkgman.Strings_Join(r.state, ", ")
			if info, berr := m.Breaking(ctx, r.version); berr != nil {
				state += ", breaking info not verified"
			} else if info.Unknown {
				state += ", breaking: unknown"
			} else if info.Breaking {
				state += ", breaking: " + info.Note
			}
			pkgman.Fmt_Fprintln(w, r.version+"\t"+state)
		}
		w.Flush()
		b.WriteString("Switch with: fh version-switch <version>\n")
	}
	if note != "" {
		b.WriteString(note + "\n")
	}
	return pkgman.Strings_TrimRight(b.String(), "\n"), nil
}
