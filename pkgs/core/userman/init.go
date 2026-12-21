package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// disclaimerChanged is the app version whose release last changed the
// disclaimer text. Raise it when the text changes, so it is shown again.
const disclaimerChanged = "0.1.0"

const disclaimerFile = "disclaimer.json"

// disclaimer is shown once, before the first setup.
var disclaimer = []string{
	"fetchhost stores your login on this machine, in ~/.fetchhost.",
	"",
	"Your password and SSH key passphrase are encrypted with AES-256-GCM",
	"(256-bit), using a random key made just for that account. Each",
	"account's key is kept in ~/.fetchhost/keys, readable only by you.",
	"Your SSH private key file is not copied: fetchhost only saves where",
	"it is, so keep that file protected as usual.",
	"",
	"This protects your login from casual reading, backups and accidental",
	"sharing, but not from someone who can use your account on this",
	"machine.",
	"",
	"Recommended: use a dedicated service account (and its own key or",
	"certificate) just for fetchhost. If you suspect misuse, you can",
	"disable that one account or revoke that one credential without",
	"affecting anyone else.",
	"",
	"fetchhost runs read-only commands, but the account's rights on your",
	"servers are the real limit. fetchhost cannot make an over-privileged",
	"account safe. You are responsible for the accounts and servers you",
	"use it with.",
	"",
}

type disclaimerState struct {
	Accepted   pkgman.Time_Time `json:"accepted"`
	AppVersion string           `json:"app_version"`
}

func (m *Manager) disclaimerPath() string {
	return pkgman.Path_filepath_Join(m.StateDir, disclaimerFile)
}

// disclaimerAccepted reports whether the current text was accepted.
func (m *Manager) disclaimerAccepted() bool {
	data, err := pkgman.OS_ReadFile(m.disclaimerPath())
	if err != nil {
		return false
	}
	var s disclaimerState
	if pkgman.JSON_Unmarshal(data, &s) != nil || s.Accepted.IsZero() {
		return false
	}
	v := semverOf(s.AppVersion)
	return pkgman.Semver_IsValid(v) && pkgman.Semver_Compare(v, semverOf(disclaimerChanged)) >= 0
}

func (m *Manager) acceptDisclaimer() error {
	data, err := pkgman.JSON_MarshalIndent(disclaimerState{Accepted: stamp(), AppVersion: m.AppVersion}, "", "    ")
	if err != nil {
		return models.NewAppError("errman.internal", err)
	}
	if err := tools.EnsureDir(m.StateDir, m.Store.DirMode); err != nil {
		return err
	}
	return tools.WriteFileAtomic(m.disclaimerPath(), append(data, '\n'), m.Store.FileMode)
}

// Init is the first-time setup: the disclaimer, the first account, the
// optional settings and the fh link. On an existing setup it asks before
// changing anything.
func (m *Manager) Init(ctx pkgman.Context_Context) (string, error) {
	uc, err := m.Store.Load()
	if err != nil {
		return "", err
	}
	if !m.disclaimerAccepted() {
		m.say(disclaimer...)
		yes, err := m.Ask.AskYesNo(ctx, "Do you accept? (y/n)")
		if err != nil {
			return "", err
		}
		if !yes {
			return "Setup stopped. Nothing was saved.", nil
		}
		if err := m.acceptDisclaimer(); err != nil {
			return "", err
		}
	}

	var out []string
	existing := len(uc.Accounts) > 0
	if existing {
		m.say("fetchhost is already set up. Accounts: " + pkgman.Strings_Join(accountNames(uc), ", ") + ".")
		yes, err := m.Ask.AskYesNo(ctx, "Add another account? (y/n)")
		if err != nil {
			return "", err
		}
		if yes {
			msg, err := m.addAsked(ctx, uc)
			if err != nil {
				return "", err
			}
			out = append(out, msg)
		}
	} else {
		msg, err := m.addAsked(ctx, uc)
		if err != nil {
			return "", err
		}
		out = append(out, msg)
	}

	msg, err := m.initSettings(ctx, existing)
	if err != nil {
		return "", err
	}
	if msg != "" {
		out = append(out, msg)
	}

	if msg, err = m.offerLink(ctx); err != nil {
		return "", err
	}
	out = append(out, msg, "Setup is done.")
	return joinLines(out), nil
}

// addAsked asks for a new account name, then adds it.
func (m *Manager) addAsked(ctx pkgman.Context_Context, uc *UserConf) (string, error) {
	suggest := pkgman.OS_Getenv("USER")
	if !ValidName(suggest) || saved(uc, suggest) {
		suggest = ""
	}
	prompt := "Account name, the name you will use in account@host:"
	if suggest != "" {
		prompt = "Account name, the name you will use in account@host [Enter = " + suggest + "]:"
	}
	for i := 0; i < tries; i++ {
		name, err := m.askLine(ctx, prompt)
		if err != nil {
			return "", err
		}
		if name == "" {
			name = suggest
		}
		switch {
		case !ValidName(name):
			m.say("Use 1 to 32 letters, digits, dots, dashes or underscores, not starting with a dot or dash.")
		case saved(uc, name):
			m.say("That account already exists.")
		default:
			return m.add(ctx, name, false)
		}
	}
	return "", models.NewAppError("userman.too_many_tries", nil)
}

// initSettings offers the two optional settings.
func (m *Manager) initSettings(ctx pkgman.Context_Context, existing bool) (string, error) {
	if existing {
		yes, err := m.Ask.AskYesNo(ctx, "Change the optional settings (terminal title, login check)? (y/n)")
		if err != nil || !yes {
			return "", err
		}
	}
	uc, err := m.Store.Load()
	if err != nil {
		return "", err
	}
	before := uc.Settings
	if uc.Settings.TerminalTitle, err = m.askToggle(ctx, "Show account@host in the terminal title?", uc.Settings.TerminalTitle); err != nil {
		return "", err
	}
	if uc.Settings.PasswordVerification, err = m.askToggle(ctx, "Check each login works once a day, before a run?", uc.Settings.PasswordVerification); err != nil {
		return "", err
	}
	if uc.Settings.TerminalTitle == before.TerminalTitle && uc.Settings.PasswordVerification == before.PasswordVerification {
		return "", nil
	}
	if err := m.Store.Save(uc); err != nil {
		return "", err
	}
	return "Saved the settings.", nil
}

// askToggle asks a yes/no question where Enter keeps the current value.
func (m *Manager) askToggle(ctx pkgman.Context_Context, question string, current bool) (bool, error) {
	state := "off"
	if current {
		state = "on"
	}
	for i := 0; i < tries; i++ {
		answer, err := m.askLine(ctx, question+" (y/n, Enter = keep "+state+"):")
		if err != nil {
			return current, err
		}
		switch pkgman.Strings_ToLower(answer) {
		case "":
			return current, nil
		case "y":
			return true, nil
		case "n":
			return false, nil
		}
		m.say("Type y or n.")
	}
	return current, models.NewAppError("userman.too_many_tries", nil)
}

////////////////////////////////////////////////////////////////////
// The fh link

// offerLink offers to make fh, a link to this program, in a folder inside
// the home folder that is on PATH. It never touches other folders and never
// replaces an fh that is not a link to a fetchhost program.
func (m *Manager) offerLink(ctx pkgman.Context_Context) (string, error) {
	exe, err := pkgman.OS_Executable()
	if err == nil {
		exe, err = pkgman.Path_filepath_EvalSymlinks(exe)
	}
	if err != nil {
		return "Could not find this program's path, so the short name fh was not made.", nil
	}
	if pkgman.Strings_Contains(exe, pkgman.Path_filepath_SeparatorString+"go-build") {
		return "This is a temporary build, so the short name fh was not made. Build the program, then run its init, or make the link yourself: ln -s <path to fetchhost> ~/.local/bin/fh", nil
	}

	home, err := pkgman.OS_UserHomeDir()
	if err != nil {
		return "Could not find your home folder, so the short name fh was not made.", nil
	}
	var place string
	for _, dir := range pkgman.Path_filepath_SplitList(pkgman.OS_Getenv("PATH")) {
		dir = expandHome(dir)
		if !pkgman.Path_filepath_IsAbs(dir) || !isUnder(dir, home) || !writableDir(dir) {
			continue
		}
		link := pkgman.Path_filepath_Join(dir, "fh")
		info, err := pkgman.OS_Lstat(link)
		if err != nil {
			place = link // free
			break
		}
		if info.Mode()&pkgman.IO_fs_ModeSymlink == 0 {
			continue // someone else's fh
		}
		target, err := pkgman.Path_filepath_EvalSymlinks(link)
		if err == nil && target == exe {
			return "The short name fh already points at this program (" + link + ").", nil
		}
		dest, _ := pkgman.OS_Readlink(link)
		if pkgman.Path_filepath_Base(dest) == "fetchhost" {
			place = link // an older fetchhost link
			break
		}
	}
	if place == "" {
		return "No folder on your PATH inside your home folder can take the short name fh. " +
			"To add one, create ~/.local/bin, add it to your PATH, and run \"fetchhost init\" again.", nil
	}

	yes, err := m.Ask.AskYesNo(ctx, "Make the short name fh as "+place+", pointing at "+exe+"? (y/n)")
	if err != nil {
		return "", err
	}
	if !yes {
		return "Did not make the short name fh.", nil
	}
	if err := tools.ReplaceSymlink(place, exe); err != nil {
		return "", err
	}
	return "Made the short name fh: " + place + " -> " + exe + ".", nil
}

// writeOK asks access() whether a file can be written.
const writeOK = 2

// semverOf adds the v that semver comparisons need.
func semverOf(v string) string {
	if pkgman.Strings_HasPrefix(v, "v") {
		return v
	}
	return "v" + v
}

// isUnder reports whether path is dir or inside it.
func isUnder(path, dir string) bool {
	rel, err := pkgman.Path_filepath_Rel(dir, path)
	return err == nil && rel != ".." && !pkgman.Strings_HasPrefix(rel, ".."+pkgman.Path_filepath_SeparatorString)
}

// writableDir reports whether dir is a folder this user can add files to.
func writableDir(dir string) bool {
	info, err := pkgman.OS_Stat(dir)
	return err == nil && info.IsDir() && pkgman.Syscall_Access(dir, writeOK) == nil
}
