// Package menuman builds help and other text shown to the user. It only
// returns strings; main does the printing.
package menuman

import (
	_ "embed"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

//go:embed assets/text.tmpl
var textTemplates string

var templates = pkgman.Text_template_Must(pkgman.Text_template_New("text").Parse(textTemplates))

// render fills one named template.
func render(name string, data any) string {
	var b pkgman.Strings_Builder
	if err := templates.ExecuteTemplate(&b, name, data); err != nil {
		// The templates are built in, so this only fails on a coding mistake.
		panic("menuman: template " + name + ": " + err.Error())
	}
	return b.String()
}

// UsageBlock is shown when fh is run with no command, and on argument errors.
func UsageBlock() string {
	return render("usage", nil)
}

// NoFHUsers is shown above the usage block when no FH user is set up yet.
func NoFHUsers() string {
	return render("no_fh_users", nil)
}

// NoticeCustomDB is the custom commands notice shown under help.
func NoticeCustomDB() string {
	return render("notice", nil)
}

// ConfirmSensitive is the question asked before a run that shows sensitive data.
func ConfirmSensitive() string {
	return render("confirm_sensitive", nil)
}

// Updates is the banner for new app and DB versions, or "" when there are none.
func Updates(app *models.AppUpdate, db *models.DBUpdate) string {
	if app == nil && db == nil {
		return ""
	}
	return render("updates", struct {
		App *models.AppUpdate
		DB  *models.DBUpdate
	}{app, db})
}

// VersionText shows the app and DB versions. An empty db means it was not loaded.
func VersionText(app, db string) string {
	return render("version", struct{ App, DB string }{app, db})
}

// Installed is shown after a first install, with what to do next.
func Installed(version, folder string) string {
	return render("installed", struct{ Version, Folder, Quoted string }{version, folder, tools.ShellQuote(folder)})
}

// General joins a title and message parts, as in "Bad args: ...".
func General(title string, parts ...string) string {
	var b pkgman.Strings_Builder
	b.WriteString(title)
	for _, p := range parts {
		b.WriteString(p)
	}
	return b.String()
}

// Columns lines up name and help in two columns. The first column is as wide
// as the longest name plus two spaces. Each line starts with indent.
func Columns(indent string, rows [][2]string) string {
	var b pkgman.Strings_Builder
	w := pkgman.Text_tabwriter_NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		if r[1] == "" {
			w.Write([]byte(indent + r[0] + "\n"))
			continue
		}
		w.Write([]byte(indent + r[0] + "\t" + r[1] + "\n"))
	}
	w.Flush()
	return pkgman.Strings_TrimRight(b.String(), "\n")
}
