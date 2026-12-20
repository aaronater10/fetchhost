package main

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/conman"
	"fetchhost/pkgs/core/models"
	"fetchhost/pkgs/core/tools"
)

// stubCredentials stands in until accounts are built. One sign-in is used for
// every host. These come from the environment, and none of them is a secret:
//
//	FH_SSH_USER  account name (default: your own user name)
//	FH_SSH_AUTH  password, key or both (default: key if FH_SSH_KEY is set)
//	FH_SSH_KEY   private key file
//	FH_SSH_CERT  certificate file, if the key has one
//
// Passwords are only asked for on the terminal, and only for real hosts.
func stubCredentials(ctx pkgman.Context_Context, conf models.Conf, plan models.Plan, targets []models.Target) (models.Credentials, *models.AppError) {
	fake := conman.FakeRunner{Tests: conf.Tests}
	onlyTests := true
	for _, t := range targets {
		onlyTests = onlyTests && fake.Has(t.Host)
	}
	if onlyTests {
		return models.Credentials{}, nil
	}

	user := pkgman.OS_Getenv("FH_SSH_USER")
	if user == "" {
		user = pkgman.OS_Getenv("USER")
	}
	c := models.Credentials{
		Account: user, SSHUsername: user,
		KeyFile: pkgman.OS_Getenv("FH_SSH_KEY"), CertFile: pkgman.OS_Getenv("FH_SSH_CERT"),
		AuthMode: models.AuthPassword,
	}
	if c.KeyFile != "" {
		c.AuthMode = models.AuthKey
	}
	if mode, ok := models.ParseAuthMode(pkgman.OS_Getenv("FH_SSH_AUTH")); ok {
		c.AuthMode = mode
	}

	var err error
	if c.AuthMode != models.AuthPassword && conman.KeyNeedsPassphrase(c.KeyFile) {
		if c.Passphrase, err = (tools.Terminal{}).AskSecret(ctx, "Passphrase for the SSH key:"); err != nil {
			return c, askError(err)
		}
	}
	switch {
	case c.AuthMode != models.AuthKey:
		c.Password, err = tools.Terminal{}.AskSecret(ctx, "Password for "+user+":")
	case plan.NeedsElevation:
		c.Password, err = tools.Terminal{}.AskSecret(ctx, "Sudo password (press Enter if none is needed):")
		if e := askError(err); e != nil && e.ID == "tools.no_terminal" {
			err = nil // a script: try sudo without a password
		}
	}
	return c, askError(err)
}

func askError(err error) *models.AppError {
	if err == nil {
		return nil
	}
	var known *models.AppError
	if pkgman.Errors_As(err, &known) {
		return known
	}
	return models.NewAppError("tools.no_terminal", err)
}
