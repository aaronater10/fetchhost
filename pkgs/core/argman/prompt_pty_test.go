//go:build linux && (amd64 || arm64)

package argman

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/tools"
)

// Linux pseudo-terminal requests (amd64 and arm64 values).
const (
	ioctlGetPtyNumber = 0x80045430
	ioctlSetPtyLock   = 0x40045431
)

const ptyChildEnv = "FH_TEST_PTY_CHILD"

// openPty opens a new pseudo-terminal pair.
func openPty(t *testing.T) (master, slave *pkgman.OS_File) {
	t.Helper()
	master, err := pkgman.OS_OpenFile("/dev/ptmx", pkgman.OS_O_RDWR, 0)
	if err != nil {
		t.Skip("no /dev/ptmx")
	}
	fd := int(master.Fd())
	if err := pkgman.Unix_IoctlSetPointerInt(fd, ioctlSetPtyLock, 0); err != nil {
		master.Close()
		t.Skip("cannot unlock the pseudo-terminal")
	}
	n, err := pkgman.Unix_IoctlGetInt(fd, ioctlGetPtyNumber)
	if err != nil {
		master.Close()
		t.Skip("cannot name the pseudo-terminal")
	}
	slave, err = pkgman.OS_OpenFile("/dev/pts/"+pkgman.Strconv_Itoa(n), pkgman.OS_O_RDWR, 0)
	if err != nil {
		master.Close()
		t.Skip("cannot open the pseudo-terminal")
	}
	return master, slave
}

// TestPromptChild runs only as the child of TestRealPromptAnswers: a
// version-switch from 0.1.0 to 0.2.0 that asks on the real terminal.
func TestPromptChild(t *testing.T) {
	if pkgman.OS_Getenv(ptyChildEnv) != "1" {
		t.Skip("child only")
	}
	in, apps := unknownSetup(t, &fakeAsk{}, true)
	in.Ask = tools.Terminal{}
	_, err := appCmd(moveSwitch)(in)
	id := "ok"
	if err != nil {
		id = err.ID
	}
	pkgman.Fmt_Println("RESULT " + id + " " + apps.Current())
}

// step waits for text from the terminal, then types send.
type step struct{ wait, send string }

func TestRealPromptAnswers(t *testing.T) {
	exe, err := pkgman.OS_Executable()
	if err != nil {
		t.Skip("no test binary path")
	}
	const choose, cont = "Choose (a/d/b/n): ", "Continue? (y/n) "
	cases := []struct {
		name  string
		steps []step
		want  string
	}{
		{"empty", []step{{choose, "\n"}}, "argman.nothing_changed 0.1.0"},
		{"other", []step{{choose, "x\n"}}, "argman.nothing_changed 0.1.0"},
		{"n", []step{{choose, "n\n"}}, "argman.nothing_changed 0.1.0"},
		{"Ctrl-D", []step{{choose, "\x04"}}, "argman.nothing_changed 0.1.0"},
		{"spaces and capital", []step{{choose, "  A  \n"}, {cont, " Y \n"}}, "ok 0.2.0"},
		{"breaking yes in full", []step{{choose, "a\n"}, {cont, "yes\n"}}, "argman.nothing_changed 0.1.0"},
		{"breaking empty", []step{{choose, "a\n"}, {cont, "\n"}}, "argman.nothing_changed 0.1.0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			master, slave := openPty(t)
			defer master.Close()
			runCtx, cancel := pkgman.Context_WithTimeout(ctx(), 30*pkgman.Time_Second)
			defer cancel()
			cmd := pkgman.OS_exec_CommandContext(runCtx, exe, "-test.run=^TestPromptChild$", "-test.count=1")
			cmd.Env = []string{ptyChildEnv + "=1", "HOME=" + t.TempDir(), "PATH=/usr/bin:/bin"}
			cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
			cmd.SysProcAttr = &pkgman.Syscall_SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			slave.Close()

			chunks := make(chan string, 64)
			go func() {
				buf := make([]byte, 4096)
				for {
					n, err := master.Read(buf)
					if n > 0 {
						chunks <- string(buf[:n])
					}
					if err != nil {
						close(chunks)
						return
					}
				}
			}()
			var seen pkgman.Strings_Builder
			// wait reads the terminal until done says the text so far is enough.
			wait := func(done func(string) bool) bool {
				for !done(seen.String()) {
					select {
					case s, ok := <-chunks:
						if !ok {
							return false
						}
						seen.WriteString(s)
					case <-runCtx.Done():
						return false
					}
				}
				return true
			}
			waitFor := func(text string) bool {
				return wait(func(s string) bool { return pkgman.Strings_Contains(s, text) })
			}
			// result is the RESULT line once it has its end of line.
			result := func(s string) (string, bool) {
				i := pkgman.Strings_Index(s, "RESULT ")
				if i < 0 {
					return "", false
				}
				line, _, ok := pkgman.Strings_Cut(s[i+len("RESULT "):], "\n")
				return pkgman.Strings_TrimSpace(line), ok
			}
			for _, s := range c.steps {
				// Each question is waited for after the answer before it.
				if !waitFor(s.wait) {
					t.Fatalf("no %q in:\n%s", s.wait, seen.String())
				}
				master.WriteString(s.send)
				rest := seen.String()
				seen.Reset()
				seen.WriteString(pkgman.Strings_ReplaceAll(rest, s.wait, "<asked>"))
			}
			if !wait(func(s string) bool { _, ok := result(s); return ok }) {
				t.Fatalf("no result in:\n%s", seen.String())
			}
			cmd.Wait()
			out := seen.String()
			line, _ := result(out)
			if line != c.want {
				t.Errorf("got %q, want %q\n%s", line, c.want, out)
			}
			if n := pkgman.Strings_Count(out, "<asked>"); n != len(c.steps) {
				t.Errorf("%d questions asked, want %d:\n%s", n, len(c.steps), out)
			}
		})
	}
}
