package models

import (
	"fetchhost/pkgs"
)

// Runner runs a plan on one target.
type Runner interface {
	Run(ctx pkgman.Context_Context, target Target, creds Credentials, plan Plan) HostResult
}

// Prompter asks questions on the terminal.
type Prompter interface {
	AskLine(prompt string) (string, error)
	AskYesNo(prompt string) (bool, error)
	AskSecret(prompt string) (Secret, error)
}

// Clock gives the current time.
type Clock interface {
	Now() pkgman.Time_Time
}
