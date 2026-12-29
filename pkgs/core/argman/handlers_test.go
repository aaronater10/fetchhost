package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/gitman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/userman"
)

// errRepo is a DB repo where every step fails.
type errRepo struct{}

var repoErr = models.NewAppError("gitman.repo_error", nil)

func (errRepo) Ensure(pkgman.Context_Context) (bool, *models.AppError) { return false, repoErr }
func (errRepo) Fetch(pkgman.Context_Context) *models.AppError          { return repoErr }
func (errRepo) Tags() ([]models.DBTag, *models.AppError)               { return nil, repoErr }
func (errRepo) Head() (models.DBRev, *models.AppError)                 { return models.DBRev{}, repoErr }
func (errRepo) ResolveRevision(string) (models.DBRev, *models.AppError) {
	return models.DBRev{}, repoErr
}
func (errRepo) TagsAt(string) ([]string, *models.AppError)      { return nil, repoErr }
func (errRepo) NewestRelease() (models.DBRev, *models.AppError) { return models.DBRev{}, repoErr }
func (errRepo) ReleaseBefore(string) (models.DBRev, *models.AppError) {
	return models.DBRev{}, repoErr
}
func (errRepo) FilesAt(string, []string) (map[string][]byte, *models.AppError) {
	return nil, repoErr
}
func (errRepo) HeaderAt(string, string) (models.DBHeader, *models.AppError) {
	return models.DBHeader{}, repoErr
}
func (errRepo) ManifestAt(string) ([]byte, []byte, *models.AppError) { return nil, nil, repoErr }
func (errRepo) Checkout(string, bool) *models.AppError               { return repoErr }
func (errRepo) Status() (models.DBRepoStatus, *models.AppError) {
	return models.DBRepoStatus{}, repoErr
}

func run(t *testing.T, name string, in HandlerInput) (string, *models.AppError) {
	t.Helper()
	c, ok := FindInternal(name)
	if !ok {
		t.Fatalf("no command %s", name)
	}
	h, ok := c.Handler()
	if !ok {
		t.Fatalf("no handler for %s", name)
	}
	if in.Ctx == nil {
		in.Ctx = ctx()
	}
	return h(in)
}

func TestDBHandlers(t *testing.T) {
	names := []string{"db-update", "db-rollback", "db-switch", "db-list", "db-version", "db-status"}
	for _, name := range names {
		_, err := run(t, name, HandlerInput{})
		wantID(t, err, "errman.internal")
		_, err = run(t, name, HandlerInput{Value: "v0.1.0", DBRepo: &gitman.Manager{Repo: errRepo{}}})
		if err != repoErr {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAsAppError(t *testing.T) {
	app := models.NewAppError("userman.no_accounts", nil)
	if asAppError(app) != app {
		t.Error("an app error is not passed as it is")
	}
	if asAppError(pkgman.Fmt_Errorf("wrapped: %w", app)) != app {
		t.Error("a wrapped app error is lost")
	}
	plain := pkgman.Errors_New("odd")
	if e := asAppError(plain); e.ID != "errman.internal" || e.Cause != plain {
		t.Errorf("plain: %v", e)
	}
}

// testUsers is a userman manager in a temp home.
func testUsers(t *testing.T, ask models.Prompter) *userman.Manager {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return &userman.Manager{
		Store: userman.Store{
			ConfFile: pkgman.Path_filepath_Join(home, ".fetchhost", "user.conf"),
			KeysDir:  pkgman.Path_filepath_Join(home, ".fetchhost", "keys"),
			DirMode:  0o700, FileMode: 0o600, KeyMode: 0o400,
		},
		StateDir: pkgman.Path_filepath_Join(home, ".fetchhost", "state"), Ask: ask, Out: &pkgman.Bytes_Buffer{}, AppVersion: "0.1.0",
	}
}

func TestUserHandlers(t *testing.T) {
	names := []string{"init", "user-add", "user-update", "user-reset", "user-remove", "user-remove-all", "user-list", "user-default"}
	// A user.conf that cannot be used stops every account command.
	bad := models.NewAppError("userman.conf_invalid", nil)
	for _, name := range names {
		_, err := run(t, name, HandlerInput{Value: "alice", UsersErr: bad})
		if err != bad {
			t.Errorf("%s: %v", name, err)
		}
		_, err = run(t, name, HandlerInput{Value: "alice", UsersErr: pkgman.Errors_New("odd")})
		wantID(t, err, "errman.internal")
	}

	// With no FH users yet, the commands say so through their own errors.
	m := testUsers(t, &scriptAsk{})
	for name, id := range map[string]string{
		"user-list": "userman.no_accounts", "user-remove-all": "userman.no_accounts",
		"user-default": "userman.no_accounts", "user-remove": "userman.no_accounts",
	} {
		_, err := run(t, name, HandlerInput{Value: "alice", Users: m})
		if err == nil || err.ID != id {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A bad name is refused before anything is asked.
	ask := &scriptAsk{}
	_, err := run(t, "user-add", HandlerInput{Value: "-bad", Users: testUsers(t, ask)})
	if err == nil || len(ask.asked) != 0 {
		t.Errorf("user-add -bad: %v %v", err, ask.asked)
	}
}

func TestShortcutHandler(t *testing.T) {
	// Under go test the program is a temporary build, so no link is made.
	m := testUsers(t, &scriptAsk{})
	out, err := run(t, "init-shortcut", HandlerInput{Users: m})
	if err != nil || !pkgman.Strings_HasPrefix(out, "This is a temporary build") {
		t.Errorf("%q %v", out, err)
	}
}

func TestHelpAndVersion(t *testing.T) {
	db := testDB(t)
	out, err := run(t, "help", HandlerInput{DB: db})
	if err != nil || !pkgman.Strings_Contains(out, "  Internal  Internal fetchhost commands") || !pkgman.Strings_Contains(out, "  Disk      Disk checks") {
		t.Errorf("help: %q %v", out, err)
	}
	if out, err := run(t, "help", HandlerInput{DB: db, Value: "Disk"}); err != nil || !pkgman.Strings_Contains(out, "inodes") {
		t.Errorf("help Disk: %q %v", out, err)
	}
	if out, err := run(t, "help", HandlerInput{DB: db, Value: "Internal"}); err != nil || !pkgman.Strings_Contains(out, "version-switch") {
		t.Errorf("help Internal: %q %v", out, err)
	}
	if _, err := run(t, "help", HandlerInput{DB: db, Value: "nope"}); err == nil {
		t.Error("help nope: no error")
	}
	// The section list starts right under the line.
	line := pkgman.Strings_Repeat("-", 72)
	if out, err := run(t, "help", HandlerInput{DB: db}); err != nil || !pkgman.Strings_Contains(out, line+"\nCommand Sections:\n") {
		t.Errorf("help: %q %v", out, err)
	}
	// Internal is first, even before Disk. The rest is A to Z, alias sections too.
	list := "Command Sections:\n  Internal  Internal fetchhost commands\n  Disk      Disk checks\n" +
		"  Quick     Short names\n  System    System checks"
	if out, err := run(t, "help", HandlerInput{DB: db}); err != nil || !pkgman.Strings_HasSuffix(out, list) {
		t.Errorf("help order: %q %v", out, err)
	}
	// "help all" has Internal first, then the DB's part in the same order.
	top := line + "\nAll Sections & Commands\n" + line + "\nInternal:\n"
	dbPart := "\n\n" + line + "\n=== Database ===\n\n"
	out, err = run(t, "help", HandlerInput{DB: db, Value: "all"})
	_, listed, okTop := pkgman.Strings_Cut(out, top)
	internal, rest, okDB := pkgman.Strings_Cut(listed, dbPart)
	if err != nil || !okTop || !okDB || pkgman.Strings_Contains(internal, "Disk:") || !pkgman.Strings_HasPrefix(rest, "Disk:\n") {
		t.Errorf("help all: %q %v", out, err)
	}
	if out, _ := run(t, "help", HandlerInput{DB: db, Value: "Internal,Disk"}); pkgman.Strings_Contains(out, line) {
		t.Errorf("help Internal,Disk has a line: %q", out)
	}
	// Without a DB, help still lists the internal commands and says why.
	dbErr := models.NewAppError("gitman.no_db", nil).With("dir", "/x/db")
	out, err = run(t, "help", HandlerInput{DBError: dbErr})
	if err != nil || !pkgman.Strings_Contains(out, "db-update") || !pkgman.Strings_Contains(out, "/x/db") {
		t.Errorf("help without DB: %q %v", out, err)
	}
	// "help all" says it in the DB's part.
	out, err = run(t, "help", HandlerInput{DBError: dbErr, Value: "all"})
	if _, why, ok := pkgman.Strings_Cut(out, dbPart); err != nil || !ok || !pkgman.Strings_Contains(why, "/x/db") {
		t.Errorf("help all without DB: %q %v", out, err)
	}
	// A name it cannot look up gives the DB's own error, not "does not exist".
	for _, name := range []string{"inodes", "Disk", "version,inodes"} {
		if _, err := run(t, "help", HandlerInput{DBError: dbErr, Value: name}); err != dbErr {
			t.Errorf("help %s without DB: %v", name, err)
		}
	}
	if out, err := run(t, "help", HandlerInput{DBError: dbErr, Value: "version"}); err != nil || !pkgman.Strings_Contains(out, "version") {
		t.Errorf("help version without DB: %q %v", out, err)
	}

	out, err = run(t, "version", HandlerInput{AppVersion: "0.1.0", DB: db})
	if err != nil || !pkgman.Strings_Contains(out, "0.1.0") || !pkgman.Strings_Contains(out, "0.4.0") {
		t.Errorf("version: %q %v", out, err)
	}
	noDB, err := run(t, "version", HandlerInput{AppVersion: "0.1.0"})
	if err != nil || pkgman.Strings_Contains(noDB, "0.4.0") || !pkgman.Strings_Contains(noDB, "0.1.0") {
		t.Errorf("version without DB: %q %v", noDB, err)
	}
}
