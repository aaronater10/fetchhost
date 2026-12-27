package tools_test

import (
	"testing"

	pkgman "fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// The prompts always use the real terminal, so only what happens before
// reading can be tested here: a cancelled run and a missing terminal.

func TestPromptCancelled(t *testing.T) {
	ctx, cancel := pkgman.Context_WithCancel(pkgman.Context_Background())
	cancel()
	var term tools.Terminal

	if _, err := term.AskLine(ctx, "Name?"); !pkgman.Errors_Is(err, pkgman.Context_Canceled) {
		t.Errorf("AskLine: %v", err)
	}
	if yes, err := term.AskYesNo(ctx, "Go on?"); yes || !pkgman.Errors_Is(err, pkgman.Context_Canceled) {
		t.Errorf("AskYesNo: %v %v", yes, err)
	}
	if s, err := term.AskSecret(ctx, "Password:"); !pkgman.Errors_Is(err, pkgman.Context_Canceled) || !s.Empty() {
		t.Errorf("AskSecret: %v", err)
	}
}

// childEnv marks the copy of this test binary that runs with no terminal.
const childEnv = "FH_TEST_PROMPT_CHILD"

// TestPromptNoTerminal runs this test binary again in a new session, which
// has no terminal, so the prompts must fail at once.
func TestPromptNoTerminal(t *testing.T) {
	if pkgman.OS_Getenv(childEnv) == "1" {
		noTerminalChild()
		return
	}
	exe, err := pkgman.OS_Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := pkgman.Context_WithTimeout(pkgman.Context_Background(), 30*pkgman.Time_Second)
	defer cancel()
	cmd := pkgman.OS_exec_CommandContext(ctx, exe, "-test.run=^TestPromptNoTerminal$", "-test.count=1")
	cmd.Env = []string{childEnv + "=1", "PATH=/usr/bin:/bin", "HOME=" + t.TempDir()}
	cmd.Dir = t.TempDir()
	cmd.SysProcAttr = &pkgman.Syscall_SysProcAttr{Setsid: true}
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("child: %v\n%s", err, got)
	}
	if want := "line tools.no_terminal\nyesno tools.no_terminal false\nsecret tools.no_terminal\n"; !pkgman.Strings_Contains(string(got), want) {
		t.Errorf("child printed:\n%s\nwant:\n%s", got, want)
	}
}

// noTerminalChild asks each kind of question and prints what came back. The
// timeout only matters if a terminal were found after all.
func noTerminalChild() {
	ctx, cancel := pkgman.Context_WithTimeout(pkgman.Context_Background(), 5*pkgman.Time_Second)
	defer cancel()
	var term tools.Terminal
	id := func(err error) string {
		if e := asAppError(err); e != nil {
			return e.ID
		}
		if err == nil {
			return "nil"
		}
		return err.Error()
	}
	_, err := term.AskLine(ctx, "Name?")
	pkgman.Fmt_Println("line", id(err))
	yes, err := term.AskYesNo(ctx, "Go on?")
	pkgman.Fmt_Println("yesno", id(err), yes)
	_, err = term.AskSecret(ctx, "Password:")
	pkgman.Fmt_Println("secret", id(err))
}

func asAppError(err error) *models.AppError {
	var e *models.AppError
	if pkgman.Errors_As(err, &e) {
		return e
	}
	return nil
}
