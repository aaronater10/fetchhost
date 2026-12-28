package models

// AppUpdate is a newer app version that is ready to install.
type AppUpdate struct {
	Version, Current string
}

// DBUpdate is a newer DB release. NeedsApp is the app version it needs first,
// or "" when this app can read it.
type DBUpdate struct {
	Version, Current, NeedsApp string
}
