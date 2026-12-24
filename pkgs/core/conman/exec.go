package conman

import (
	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// sudoStarted is printed by an elevated command once sudo let it in. What
// comes before it is sudo talking, and without it the command never ran.
const sudoStarted = "fetchhost-sudo-started"

// exec runs one command in a session of its own and returns what it printed,
// normal and error text together. Only runPlan calls it, right after the
// danger check. It returns when ctx ends, even if the host stopped answering.
func (r *SSHRunner) exec(ctx pkgman.Context_Context, client *pkgman.SSH_Client, creds models.Credentials, item models.RunItem) (string, error) {
	command := pkgman.Strings_Join(r.conf.ExecShell, " ") + " "
	var input []byte
	if !item.Elevate {
		command += tools.ShellQuote(item.Command)
	} else {
		// The host decides whether the account may use sudo. The command gets
		// empty input: when sudo does not ask for the password, the command
		// could read it instead.
		command += tools.ShellQuote("echo " + sudoStarted + "; exec </dev/null; " + item.Command)
		if creds.Password.Empty() {
			command = "sudo -n " + command
		} else {
			command = "sudo -S -p '' " + command
			input = append(append(input, creds.Password.Bytes()...), '\n')
		}
	}

	out := &output{max: r.conf.MaxOutputMB << 20, full: make(chan struct{})}
	ctx, stop := pkgman.Context_WithCancel(ctx)
	defer stop() // closes the session

	done := make(chan error, 1)
	go func() {
		defer clear(input)
		session, err := client.NewSession()
		if err != nil {
			done <- err
			return
		}
		pkgman.Context_AfterFunc(ctx, func() { session.Close() })
		if r.conf.RequestPTY {
			// No echo, so the sudo password is never sent back.
			modes := pkgman.SSH_TerminalModes{pkgman.SSH_ECHO: 0, pkgman.SSH_OPOST: 0}
			if err := session.RequestPty("dumb", 24, 500, modes); err != nil {
				done <- err
				return
			}
		}
		session.Stdin = pkgman.Bytes_NewReader(input)
		session.Stdout, session.Stderr = out, out
		if err := session.Start(command); err != nil {
			done <- err
			return
		}
		done <- session.Wait()
	}()

	var err error
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-out.full:
		err = errOutputCut
	case err = <-done:
		var exit *pkgman.SSH_ExitError
		switch {
		case out.isFull():
			err = errOutputCut
		case pkgman.Errors_As(err, &exit):
			// The exit status does not decide success, the output does.
			errman.Debug(pkgman.Fmt_Sprintf("%s: exit status %d", item.RootOSCmd, exit.ExitStatus()))
			err = nil
		case err != nil:
			errman.Debug(item.RootOSCmd + ": " + err.Error())
			return "", err
		}
	}

	text := out.String()
	if item.Elevate {
		rest, started := afterSudo(text)
		if !started {
			return "", sudoError(text, creds, item)
		}
		text = rest
	}
	return text, err
}

// afterSudo returns the text after the started line.
func afterSudo(text string) (string, bool) {
	for text != "" {
		line, rest := text, ""
		if end := pkgman.Strings_IndexByte(text, '\n'); end >= 0 {
			line, rest = text[:end], text[end+1:]
		}
		// The whole line must match: sudo can quote the command in an error.
		if pkgman.Strings_TrimSpace(line) == sudoStarted {
			return rest, true
		}
		text = rest
	}
	return "", false
}

// sudoError says why sudo did not run the command.
func sudoError(text string, creds models.Credentials, item models.RunItem) *models.AppError {
	errman.Debug(item.RootOSCmd + ": sudo: " + pkgman.Strings_TrimSpace(text))
	if !creds.Password.Empty() {
		for _, sign := range []string{"try again", "incorrect password", "password is required", "no password was provided"} {
			if pkgman.Strings_Contains(text, sign) {
				return models.NewAppError("conman.sudo_password", nil).
					With("account", creds.Account).With("user", creds.SSHUsername)
			}
		}
	}
	return models.NewAppError("conman.sudo_denied", nil).
		With("command", item.RootCmd).With("user", creds.SSHUsername)
}

// output collects what a command prints, up to max bytes.
type output struct {
	max  int
	full chan struct{} // closed when there was more than max

	lock pkgman.Sync_Mutex
	buf  pkgman.Bytes_Buffer
	over bool
}

// Write returns an error once there is too much, which stops the reading.
func (o *output) Write(p []byte) (int, error) {
	o.lock.Lock()
	defer o.lock.Unlock()
	if o.over {
		return 0, errOutputCut
	}
	if room := o.max - o.buf.Len(); len(p) > room {
		o.buf.Write(p[:room])
		o.over = true
		close(o.full)
		return room, errOutputCut
	}
	return o.buf.Write(p)
}

func (o *output) isFull() bool {
	o.lock.Lock()
	defer o.lock.Unlock()
	return o.over
}

func (o *output) String() string {
	o.lock.Lock()
	defer o.lock.Unlock()
	return o.buf.String()
}
