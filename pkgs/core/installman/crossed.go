package installman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// CrossedVersion is a breaking, or unknown, version that a move passes.
type CrossedVersion struct {
	Version string
	Info    models.BreakingInfo
}

// Crossed lists the breaking versions a move from one version to another
// passes, oldest first. Moving up passes everything after from, up to the
// target. Going back undoes everything after the target, up to from.
//
// A version in between that cannot be checked is Unknown; a target that
// cannot be checked is an error. complete is false when the release list
// could not be read, so only installed versions were checked.
func (m *Manager) Crossed(ctx pkgman.Context_Context, from, to string) (list []CrossedVersion, complete bool, err *models.AppError) {
	low, high := from, to
	if compare(low, high) > 0 {
		low, high = high, low
	}
	installed, err := m.Installed()
	if err != nil {
		return nil, false, err
	}
	releases, rerr := m.Releases(ctx)

	found := map[string]bool{}
	add := func(v string, stable bool) {
		inRange := compare(v, low) > 0 && compare(v, high) <= 0
		if inRange && (stable || v == from || v == to || sameDevLine(v, from) || sameDevLine(v, to)) {
			found[v] = true
		}
	}
	for _, in := range installed {
		add(in.Version, isStable(in.Version))
	}
	for _, r := range releases {
		add(r.Version, isStable(r.Version) && !r.Prerelease)
	}
	add(to, true)

	versions := make([]string, 0, len(found))
	for v := range found {
		versions = append(versions, v)
	}
	pkgman.Sort_Slice(versions, func(i, j int) bool { return compare(versions[i], versions[j]) < 0 })
	for _, v := range versions {
		info, berr := m.Breaking(ctx, v)
		if berr != nil {
			if v == to || ctx.Err() != nil {
				return nil, false, berr
			}
			info = models.BreakingInfo{Unknown: true}
		}
		if info.Breaking || info.Unknown {
			list = append(list, CrossedVersion{v, info})
		}
	}
	return list, rerr == nil, nil
}

// sameDevLine says whether v and end are both pre-releases of one version.
// Others never had that pre-release, so its changes do not concern them.
func sameDevLine(v, end string) bool {
	a, _, dev := pkgman.Strings_Cut(v, "-")
	b, _, endDev := pkgman.Strings_Cut(end, "-")
	return dev && endDev && a == b
}
