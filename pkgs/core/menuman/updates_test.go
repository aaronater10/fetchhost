package menuman

import (
	"testing"

	"fetchhost/pkgs/core/models"
)

func TestUpdates(t *testing.T) {
	const line = "========================================================================\n"
	app := &models.AppUpdate{Version: "0.2.0", Current: "0.1.0"}
	db := &models.DBUpdate{Version: "v0.1.1", Current: "v0.1.0"}
	const appText = "  App Update Available: 0.2.0 (you have 0.1.0)\n  Run: fh update\n"
	const dbText = "  DB Update Available: v0.1.1 (you have v0.1.0)\n  Run: fh db-update\n"
	for _, c := range []struct {
		name string
		app  *models.AppUpdate
		db   *models.DBUpdate
		want string
	}{
		{"none", nil, nil, ""},
		{"app", app, nil, line + appText + line},
		{"db", nil, db, line + dbText + line},
		{"both", app, db, line + appText + "\n" + dbText + line},
		{"db needs a newer app", nil, &models.DBUpdate{Version: "v0.2.0", Current: "v0.1.0", NeedsApp: "0.2.0"},
			line + "  DB Update Available: v0.2.0 (you have v0.1.0)\n  Needs fetchhost 0.2.0 or newer. Run: fh update\n" + line},
	} {
		if got := Updates(c.app, c.db); got+"\n" != c.want && got != c.want {
			t.Errorf("%s:\n%s\nwant:\n%s", c.name, got, c.want)
		}
	}
}
