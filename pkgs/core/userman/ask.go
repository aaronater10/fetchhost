package userman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// tries is how many times a question is asked again after a bad answer.
const tries = 3

// Manager runs the account commands. Questions go to Ask and notes to Out,
// so stdout keeps only the command's result.
type Manager struct {
	Store      Store
	StateDir   string
	Ask        models.Prompter
	Out        pkgman.IO_Writer
	AppVersion string
	LinkTarget string       // what the fh shortcut points at, "" = this program's own file
	Clock      models.Clock // nil = the system clock
}

func (m *Manager) now() pkgman.Time_Time {
	if m.Clock != nil {
		return m.Clock.Now()
	}
	return pkgman.Time_Now()
}

func (m *Manager) say(lines ...string) {
	for _, l := range lines {
		pkgman.Fmt_Fprintln(m.Out, l)
	}
}

// askLine asks a question and returns the trimmed answer.
func (m *Manager) askLine(ctx pkgman.Context_Context, prompt string) (string, error) {
	return m.Ask.AskLine(ctx, prompt)
}

// askSecret asks for a secret without showing it. Empty answers and answers
// that start with a space are refused. With allowBlank an empty answer is
// returned as empty, meaning "keep" or "skip".
func (m *Manager) askSecret(ctx pkgman.Context_Context, prompt string, allowBlank bool) (models.Secret, error) {
	for i := 0; i < tries; i++ {
		s, err := m.Ask.AskSecret(ctx, prompt)
		if err != nil {
			s.Wipe()
			return models.Secret{}, err
		}
		b := s.Bytes()
		switch {
		case len(b) == 0 && allowBlank:
			return s, nil
		case len(b) == 0:
			m.say("It cannot be empty.")
		case b[0] == ' ':
			m.say("It cannot start with a space.")
		default:
			return s, nil
		}
		s.Wipe()
	}
	return models.Secret{}, models.NewAppError("userman.too_many_tries", nil)
}

// askNewSecret asks for a secret twice and returns it once both match.
func (m *Manager) askNewSecret(ctx pkgman.Context_Context, what string, allowBlank bool) (models.Secret, error) {
	blank := ""
	if allowBlank {
		blank = " (Enter = skip)"
	}
	for i := 0; i < tries; i++ {
		first, err := m.askSecret(ctx, what+blank+":", allowBlank)
		if err != nil || first.Empty() {
			return first, err
		}
		second, err := m.askSecret(ctx, "Type it again:", false)
		if err != nil {
			first.Wipe()
			return models.Secret{}, err
		}
		same := string(first.Bytes()) == string(second.Bytes())
		second.Wipe()
		if same {
			return first, nil
		}
		first.Wipe()
		m.say("They do not match. Try again.")
	}
	return models.Secret{}, models.NewAppError("userman.too_many_tries", nil)
}

// askMode asks for the sign-in mode. current is kept on Enter when set.
func (m *Manager) askMode(ctx pkgman.Context_Context, current models.AuthMode) (models.AuthMode, error) {
	prompt := "Sign-in mode: password, key or both:"
	if current != "" {
		prompt = "Sign-in mode: password, key or both [Enter = keep " + string(current) + "]:"
	}
	for i := 0; i < tries; i++ {
		answer, err := m.askLine(ctx, prompt)
		if err != nil {
			return "", err
		}
		if answer == "" && current != "" {
			return current, nil
		}
		if mode, ok := models.ParseAuthMode(pkgman.Strings_ToLower(answer)); ok {
			return mode, nil
		}
		m.say("Type password, key or both.")
	}
	return "", models.NewAppError("userman.too_many_tries", nil)
}

// askUser asks for the SSH username.
func (m *Manager) askUser(ctx pkgman.Context_Context, current string, keep bool) (string, error) {
	prompt := "SSH username [Enter = " + current + "]:"
	if keep {
		prompt = "SSH username [Enter = keep " + quoteName(current) + "]:"
	}
	for i := 0; i < tries; i++ {
		answer, err := m.askLine(ctx, prompt)
		if err != nil {
			return "", err
		}
		if answer == "" {
			return current, nil
		}
		if validSSHUser(answer) {
			return answer, nil
		}
		m.say("Use up to 64 characters with no spaces.")
	}
	return "", models.NewAppError("userman.too_many_tries", nil)
}

// validSSHUser allows the names servers use, including DOMAIN\user and
// user@domain forms, but no spaces or control characters.
func validSSHUser(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

func needsPassword(mode models.AuthMode) bool {
	return mode == models.AuthPassword || mode == models.AuthBoth
}

func needsKey(mode models.AuthMode) bool {
	return mode == models.AuthKey || mode == models.AuthBoth
}

// expandHome turns a leading ~/ into the home folder.
func expandHome(path string) string {
	if path == "~" || pkgman.Strings_HasPrefix(path, "~/") {
		if home, err := pkgman.OS_UserHomeDir(); err == nil {
			return pkgman.Path_filepath_Join(home, path[1:])
		}
	}
	return path
}

// wipeAll clears every secret in the map.
func wipeAll(secrets map[string]models.Secret) {
	for k, s := range secrets {
		s.Wipe()
		delete(secrets, k)
	}
}
