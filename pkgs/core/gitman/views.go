package gitman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// List fetches, then lists the release tags newest first, marking the current
// one and those this app cannot read.
func (m *Manager) List(ctx pkgman.Context_Context) (string, *models.AppError) {
	if err := m.Repo.Fetch(ctx); err != nil {
		if _, herr := m.Repo.Head(); herr != nil {
			return "", err
		}
		m.say("Could not check for new database versions (" + err.Args["reason"] + "), so the local copy is listed.")
	}
	tags, err := m.Repo.Tags()
	if err != nil {
		return "", err
	}
	head, err := m.Repo.Head()
	if err != nil {
		return "", err
	}
	fresh := m.fresh()

	var b pkgman.Strings_Builder
	if len(tags) == 0 {
		b.WriteString("No database release tags yet.")
	} else {
		w := pkgman.Text_tabwriter_NewWriter(&b, 0, 0, 3, ' ', 0)
		pkgman.Fmt_Fprintln(w, "TAG\tCOMMIT\tSTATE")
		for _, t := range tags {
			var state []string
			if t.Hash == head.Hash && !fresh {
				state = append(state, "current")
			}
			if r := m.Readable(t.Hash); r != "" {
				state = append(state, r)
			} else {
				state = append(state, "readable")
			}
			pkgman.Fmt_Fprintln(w, t.Name+"\t"+t.Hash[:7]+"\t"+pkgman.Strings_Join(state, ", "))
		}
		w.Flush()
		b.WriteString("Switch with: fh db-switch <tag>")
	}
	if !fresh && len(head.Tags) == 0 {
		b.WriteString("\nThe current database (" + head.Short + ") has no release tag.")
	}
	return pkgman.Strings_TrimRight(b.String(), "\n"), nil
}

// Version shows the current tag(s), commit and whether this app can read it.
func (m *Manager) Version() (string, *models.AppError) {
	st, err := m.Repo.Status()
	if err != nil {
		return "", err
	}
	if st.Fresh {
		return "", models.NewAppError("gitman.no_db", nil).With("dir", m.DBDir)
	}
	tag := "none"
	if len(st.Head.Tags) > 0 {
		tag = pkgman.Strings_Join(st.Head.Tags, ", ")
	}
	return rows([][2]string{
		{"DB version:", tag},
		{"Commit:", st.Head.Short},
		{"Readable:", m.readableText(st.Head.Hash)},
		{"Signed record:", m.recordText()},
	}), nil
}

// StatusText fetches, then shows where the DB stands.
func (m *Manager) StatusText(ctx pkgman.Context_Context) (string, *models.AppError) {
	fetchErr := m.Repo.Fetch(ctx)
	st, err := m.Repo.Status()
	if err != nil {
		if fetchErr != nil {
			return "", fetchErr
		}
		return "", err
	}
	if st.Fresh {
		return "", models.NewAppError("gitman.no_db", nil).With("dir", m.DBDir)
	}

	newest := "none"
	if st.Newest.Hash != "" {
		newest = Label(st.Newest)
	}
	position := "on the mainline"
	if !st.OnMainline {
		position = "detached (after db-rollback or db-switch)"
	}
	switch {
	case st.Behind < 0:
		position += ", not on the mainline history"
	case st.Behind > 0:
		position += ", " + plural(st.Behind, "newer release") + " available"
	case st.Newest.Hash == "":
		position += ", and there is no release yet"
	case st.Head.Hash == st.Newest.Hash:
		position += ", at the newest release"
	default:
		position += ", at a commit after the newest release"
	}
	if fetchErr != nil {
		position += " (could not check for newer: " + fetchErr.Args["reason"] + ")"
	}
	edited := "none"
	if len(st.Edited) > 0 {
		edited = quoteAll(st.Edited) + " (run \"fh db-update\" to restore)"
	}
	return rows([][2]string{
		{"DB version:", Label(st.Head)},
		{"Newest release:", newest},
		{"Position:", position},
		{"Edited files:", edited},
		{"Readable:", m.readableText(st.Head.Hash)},
		{"Signed record:", m.recordText()},
	}), nil
}

func (m *Manager) fresh() bool {
	st, err := m.Repo.Status()
	return err == nil && st.Fresh
}

func (m *Manager) readableText(hash string) string {
	if r := m.Readable(hash); r != "" {
		return "no, " + r
	}
	return "yes"
}

func (m *Manager) recordText() string {
	if !m.CheckRecord {
		return "not checked (development run)"
	}
	if err := tools.CheckDBRecord(m.StateDir, m.DBDir, m.Managed, m.Keys); err != nil {
		return "FAILED: " + errman.Text(err)
	}
	return "ok"
}

func rows(r [][2]string) string {
	var b pkgman.Strings_Builder
	w := pkgman.Text_tabwriter_NewWriter(&b, 0, 0, 1, ' ', 0)
	for _, row := range r {
		pkgman.Fmt_Fprintln(w, row[0]+"\t"+row[1])
	}
	w.Flush()
	return pkgman.Strings_TrimRight(b.String(), "\n")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return pkgman.Strconv_Itoa(n) + " " + word + "s"
}
