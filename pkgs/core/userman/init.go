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
	"------------------------------ DISCLAIMER ------------------------------",
	"",
	"fetchhost stores your SSH login(s) on this machine, in ~/.fetchhost.",
	"",
	"Your SSH passwords and key passphrases are encrypted with AES-256-GCM",
	"(256-bit), using a random key made just for each FH user. Each",
	"FH user's key is kept in ~/.fetchhost/keys, readable only by you.",
	"Your SSH private key file is not copied: fetchhost only saves its",
	"path, so keep that file protected as usual.",
	"",
	"This protects your SSH logins from casual reading, backups and",
	"accidental sharing, but not from someone who can sign in to this",
	"machine as you.",
	"",
	"Recommended: use a dedicated SSH service account (and its own key or",
	"certificate) just for fetchhost. If you suspect misuse, you can",
	"disable that one SSH account or revoke that one credential without",
	"affecting anyone else.",
	"",
	"fetchhost runs read-only commands, but the SSH account's rights on your",
	"servers are the real limit. fetchhost cannot make an over-privileged",
	"SSH account safe. You are responsible for the SSH accounts and servers",
	"you use it with.",
	"",
	"------------------------------------------------------------------------",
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

// Init is the first-time setup: the disclaimer, the first FH user, the
// optional settings and the fh shortcut. On an existing setup it asks before
// changing anything. Each part ends with a blank line, so the parts stand
// apart, and its result is shown as soon as it is done.
func (m *Manager) Init(ctx pkgman.Context_Context) (string, error) {
	uc, err := m.Store.Load()
	if err != nil {
		return "", err
	}
	if !m.disclaimerAccepted() {
		m.say(disclaimer...)
		yes, err := m.Ask.AskYesNo(ctx, "Do you accept the above disclaimer? (y/n)")
		if err != nil {
			return "", err
		}
		if !yes {
			return "Setup stopped. Nothing was saved.", nil
		}
		if err := m.acceptDisclaimer(); err != nil {
			return "", err
		}
		m.say("")
	}

	existing := len(uc.Accounts) > 0
	if existing {
		m.say("Already set up. FH users: " + quoteNames(accountNames(uc)) + ".")
		yes, err := m.Ask.AskYesNo(ctx, "Add another FH user? (y/n)")
		if err != nil {
			return "", err
		}
		if yes {
			msg, err := m.addAsked(ctx, uc)
			if err != nil {
				return "", err
			}
			m.say(msg)
		}
	} else {
		msg, err := m.addAsked(ctx, uc)
		if err != nil {
			return "", err
		}
		m.say(msg)
	}
	m.say("")

	msg, err := m.initSettings(ctx, existing)
	if err != nil {
		return "", err
	}
	if msg != "" {
		m.say(msg)
	}
	m.say("")

	if msg, err = m.offerLink(ctx); err != nil {
		return "", err
	}
	m.say(msg, "")
	return "Setup is done.", nil
}

// addAsked asks for a new FH user name, then adds it.
func (m *Manager) addAsked(ctx pkgman.Context_Context, uc *UserConf) (string, error) {
	suggest := pkgman.OS_Getenv("USER")
	if !ValidName(suggest) || saved(uc, suggest) {
		suggest = ""
	}
	prompt := "FH user name:"
	if suggest != "" {
		prompt = "FH user name [Enter = " + suggest + "]:"
	}
	m.say(fhUserNote...)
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
			m.say("FH user " + quoteName(name) + " already exists.")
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
	if uc.Settings.TerminalTitle, err = m.askToggle(ctx, "Show fh-user@host in the terminal title?", uc.Settings.TerminalTitle); err != nil {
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
// The fh shortcut

// Shortcut makes or checks the fh shortcut, as the last step of init does.
func (m *Manager) Shortcut(ctx pkgman.Context_Context) (string, error) {
	return m.offerLink(ctx)
}

// offerLink offers to make the fh shortcut, a link to LinkTarget, in
// ~/.local/bin or ~/bin, whichever is on PATH first in that order. Other
// folders on PATH often belong to a tool (nvm, go, cargo) and are never used.
// It never replaces an fh that is not a link to a fetchhost program.
func (m *Manager) offerLink(ctx pkgman.Context_Context) (string, error) {
	exe, err := pkgman.OS_Executable()
	if err == nil {
		exe, err = pkgman.Path_filepath_EvalSymlinks(exe)
	}
	if err != nil {
		return "Could not find this program's path, so the \"fh\" command shortcut was not made.", nil
	}
	if pkgman.Strings_Contains(exe, pkgman.Path_filepath_SeparatorString+"go-build") {
		return "This is a temporary build, so the \"fh\" command shortcut was not made. Build the program, then run its init-shortcut, or make it yourself: ln -s <path to fetchhost> ~/.local/bin/fh", nil
	}

	target := m.LinkTarget
	if target == "" {
		target = exe
	}

	home, err := pkgman.OS_UserHomeDir()
	if err != nil {
		return "Could not find your home folder, so the \"fh\" command shortcut was not made.", nil
	}
	onPath := map[string]bool{}
	for _, dir := range pkgman.Path_filepath_SplitList(pkgman.OS_Getenv("PATH")) {
		onPath[pkgman.Path_filepath_Clean(expandHome(dir))] = true
	}
	var place, taken string
	for _, dir := range shortcutDirs(home) {
		if !onPath[dir] {
			continue
		}
		// On PATH but not made yet: making it is enough for fh to work.
		if err := pkgman.OS_MkdirAll(dir, shortcutDirMode); err != nil || !writableDir(dir) {
			continue
		}
		link := pkgman.Path_filepath_Join(dir, "fh")
		info, err := pkgman.OS_Lstat(link)
		if err != nil {
			place = link // free
			break
		}
		if info.Mode()&pkgman.IO_fs_ModeSymlink != 0 {
			dest, _ := pkgman.OS_Readlink(link)
			real, err := pkgman.Path_filepath_EvalSymlinks(link)
			// A link straight to one installed version would miss updates.
			if err == nil && (dest == target || real == exe && dest != exe) {
				return "The \"fh\" command shortcut is already created and points at: \"" + link + "\" -> \"" + dest + "\"", nil
			}
			if pkgman.Path_filepath_Base(dest) == "fetchhost" {
				place = link // an older fetchhost link
				break
			}
		}
		taken = link // someone else's fh
	}
	if place == "" {
		if taken != "" {
			return "No \"fh\" command shortcut made: \"" + taken + "\" is another program. Remove or rename it, then run init-shortcut again.", nil
		}
		return noShortcutDir(), nil
	}

	yes, err := m.Ask.AskYesNo(ctx, "Make \"fh\" command shortcut at "+place+", pointing at "+target+"? (y/n)")
	if err != nil {
		return "", err
	}
	if !yes {
		return "Did not make the \"fh\" command shortcut.", nil
	}
	if err := tools.ReplaceSymlink(place, target); err != nil {
		return "", err
	}
	return "Made \"fh\" command shortcut: \"" + place + "\" -> \"" + target + "\"\n" +
		"If \"fh\" is not found in this terminal, run \"hash -r\", open a new terminal, or log out and back in.", nil
}

// shortcutDirMode is used when ~/.local/bin or ~/bin is on PATH but missing.
const shortcutDirMode = 0o700

// shortcutDirs are the folders the shortcut may go in, best first.
func shortcutDirs(home string) []string {
	return []string{
		pkgman.Path_filepath_Join(home, ".local", "bin"),
		pkgman.Path_filepath_Join(home, "bin"),
	}
}

// noShortcutDir says how to put ~/.local/bin on PATH, in the startup file of
// the user's shell.
func noShortcutDir() string {
	file := "~/.profile"
	switch pkgman.Path_filepath_Base(pkgman.OS_Getenv("SHELL")) {
	case "zsh":
		file = "~/.zshrc"
	case "bash":
		file = "~/.bashrc"
		if pkgman.Runtime_GOOS == "darwin" {
			file = "~/.bash_profile"
		}
	}
	return "No \"fh\" command shortcut made: ~/.local/bin is not on your PATH. Run these, open a new terminal, and run init-shortcut again:\n" +
		"  mkdir -p ~/.local/bin\n" +
		"  echo 'export PATH=\"$HOME/.local/bin:$PATH\"' >> " + file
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

// writableDir reports whether dir is a folder this user can add files to.
func writableDir(dir string) bool {
	info, err := pkgman.OS_Stat(dir)
	return err == nil && info.IsDir() && pkgman.Syscall_Access(dir, writeOK) == nil
}
