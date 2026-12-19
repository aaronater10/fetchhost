package models

import (
	"fetchhost/pkgs"
)

// Runner runs a plan on one target.
type Runner interface {
	Run(ctx pkgman.Context_Context, target Target, creds Credentials, plan Plan) HostResult
}

// Prompter asks questions on the terminal. Cancelling ctx ends the wait.
type Prompter interface {
	AskLine(ctx pkgman.Context_Context, prompt string) (string, error)
	AskYesNo(ctx pkgman.Context_Context, prompt string) (bool, error)
	AskSecret(ctx pkgman.Context_Context, prompt string) (Secret, error)
}

// Clock gives the current time.
type Clock interface {
	Now() pkgman.Time_Time
}
