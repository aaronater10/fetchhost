package installman

import (
	"testing"

	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

func TestCrossed(t *testing.T) {
	needShell(t)
	key := newKey(t)
	m, rel := newManager(t, key)
	mark := func(note string) string { return `{"breaking": true, "note": "` + note + `"}` }
	install(t, m, "0.1.0", "0.1.0", mark("one"))
	install(t, m, "0.2.0", "0.2.0", mark("two")) // no longer published
	for v, breaking := range map[string]string{
		"0.1.0-dev.1": "", "0.1.0-dev.2": mark("dev two"), "0.1.0-dev.3": "",
		"0.3.0-dev.1": mark("dev of three"), "0.3.0": "", "0.4.0": mark("four"), "0.5.0": "",
	} {
		publish(t, rel, key, release{version: v, breaking: breaking})
	}

	for _, c := range []struct{ from, to, want string }{
		{"0.1.0", "0.2.0", "0.2.0 two"},
		{"0.1.0", "0.3.0", "0.2.0 two"}, // skipped over
		{"0.1.0", "0.5.0", "0.2.0 two|0.4.0 four"},
		{"0.2.0", "0.3.0", ""}, // the version left behind does not count
		{"0.4.0", "0.5.0", ""},
		// Going back undoes the current version, and not the target.
		{"0.2.0", "0.1.0", "0.2.0 two"},
		{"0.5.0", "0.1.0", "0.2.0 two|0.4.0 four"},
		{"0.5.0", "0.4.0", ""},
		// Dev versions count for someone on a dev version of the same release.
		{"0.1.0-dev.1", "0.1.0-dev.3", "0.1.0-dev.2 dev two"},
		{"0.1.0-dev.1", "0.1.0", "0.1.0-dev.2 dev two|0.1.0 one"},
		{"0.1.0-dev.3", "0.1.0-dev.1", "0.1.0-dev.2 dev two"},
		{"0.2.0", "0.3.0-dev.1", "0.3.0-dev.1 dev of three"},
		{"0.1.0", "0.1.0", ""},
	} {
		list, complete, err := m.Crossed(ctx(), c.from, c.to)
		var got []string
		for _, x := range list {
			got = append(got, x.Version+" "+x.Info.Note)
		}
		if err != nil || !complete || pkgman.Strings_Join(got, "|") != c.want {
			t.Errorf("%s to %s: %q %v %v, want %q", c.from, c.to, got, complete, err, c.want)
		}
	}
}

func TestCrossedUnreadable(t *testing.T) {
	needShell(t)
	key := newKey(t)
	m, rel := newManager(t, key)
	install(t, m, "0.1.0", "0.1.0", `{"breaking": false, "note": ""}`)
	publish(t, rel, key, release{version: "0.2.0", badSig: true})
	publish(t, rel, key, release{version: "0.3.0"})

	// One in between that cannot be checked is unknown; a target is refused.
	list, complete, err := m.Crossed(ctx(), "0.1.0", "0.3.0")
	if err != nil || !complete || len(list) != 1 || list[0].Version != "0.2.0" || !list[0].Info.Unknown {
		t.Errorf("in between: %+v %v %v", list, complete, err)
	}
	_, _, err = m.Crossed(ctx(), "0.1.0", "0.2.0")
	wantID(t, err, "installman.signature_bad")

	// Offline, the installed versions are checked and the answer is not complete.
	m, _ = newManager(t, key)
	m.Source = &fakeSource{err: models.NewAppError("installman.download_failed", nil)}
	install(t, m, "0.1.0", "0.1.0", `{"breaking": false, "note": ""}`)
	install(t, m, "0.2.0", "0.2.0", `{"breaking": true, "note": "two"}`)
	install(t, m, "0.3.0", "0.3.0", `{"breaking": false, "note": ""}`)
	list, complete, err = m.Crossed(ctx(), "0.3.0", "0.1.0")
	if err != nil || complete || len(list) != 1 || list[0].Version != "0.2.0" {
		t.Errorf("offline: %+v %v %v", list, complete, err)
	}
}
