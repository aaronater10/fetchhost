package tools

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// Terminal asks questions on the user's terminal, not on stdin, so it works
// when hosts are piped in. It implements models.Prompter.
type Terminal struct{}

// AskLine asks for one line and returns it without surrounding spaces.
// Ctrl-D gives an empty answer.
func (Terminal) AskLine(ctx pkgman.Context_Context, prompt string) (string, error) {
	answer, err := ask(ctx, prompt, func(tty *pkgman.OS_File) ([]byte, error) {
		line, err := pkgman.Bufio_NewReader(tty).ReadString('\n')
		if pkgman.Errors_Is(err, pkgman.IO_EOF) {
			tty.WriteString("\n")
			err = nil
		}
		return []byte(line), err
	})
	return pkgman.Strings_TrimSpace(string(answer)), err
}

// AskYesNo reports whether the answer was y. Anything else is a no.
func (t Terminal) AskYesNo(ctx pkgman.Context_Context, prompt string) (bool, error) {
	answer, err := t.AskLine(ctx, prompt)
	return pkgman.Strings_ToLower(answer) == "y", err
}

// AskSecret asks for a password without showing it. The answer is returned
// exactly as typed.
func (Terminal) AskSecret(ctx pkgman.Context_Context, prompt string) (models.Secret, error) {
	answer, err := ask(ctx, prompt, func(tty *pkgman.OS_File) ([]byte, error) {
		b, err := pkgman.Term_ReadPassword(int(tty.Fd()))
		tty.WriteString("\n") // Enter was not shown either
		if pkgman.Errors_Is(err, pkgman.IO_EOF) {
			err = nil
		}
		return b, err
	})
	return models.NewSecret(answer), err
}

// ask shows the prompt and waits for read or for ctx to end.
func ask(ctx pkgman.Context_Context, prompt string, read func(tty *pkgman.OS_File) ([]byte, error)) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	tty, err := pkgman.OS_OpenFile("/dev/tty", pkgman.OS_O_RDWR, 0)
	if err != nil {
		return nil, models.NewAppError("tools.no_terminal", nil)
	}

	// Reading a password hides what is typed. Remember the settings, so
	// Ctrl-C does not leave the terminal that way.
	fd := int(tty.Fd())
	before, err := pkgman.Term_GetState(fd)
	if err != nil {
		tty.Close()
		return nil, models.NewAppError("tools.no_terminal", nil)
	}
	if _, err := tty.WriteString(prompt + " "); err != nil {
		tty.Close()
		return nil, models.NewAppError("tools.no_terminal", err)
	}

	type reply struct {
		answer []byte
		err    error
	}
	done := make(chan reply, 1)
	go func() {
		defer tty.Close() // here, as a cancelled read may still be using it
		answer, err := read(tty)
		done <- reply{answer, err}
	}()
	select {
	case r := <-done:
		return r.answer, r.err
	case <-ctx.Done():
		pkgman.Term_Restore(fd, before)
		return nil, ctx.Err()
	}
}
