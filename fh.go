package main

/*
Fetchhost - easily and securely fetch data from systems over SSH
*/

// Imports
import (
	_ "embed"

	"fetchhost/pkgs"
	"fetchhost/pkgs/core/boot"
	"fetchhost/pkgs/core/errman"
	"fetchhost/pkgs/core/models"
)

// version is the app version. A release build can set it with
// -ldflags "-X main.version=1.2.3".
var version = "0.1.0"

//go:embed conf/fetchhost.conf
var embeddedConf []byte

func main() {
	pkgman.OS_Exit(run())
}

func run() int {
	defer errman.Close()

	_, err := boot.Init(boot.Options{
		Conf:       embeddedConf,
		AppVersion: version,
		DevRoot:    sourceDir(),
	})
	if err != nil {
		return errman.Report(err)
	}
	return models.ExitOK
}

// sourceDir returns the folder this file was built from (the project folder).
func sourceDir() string {
	_, file, _, ok := pkgman.Runtime_Caller(0)
	if !ok || !pkgman.Path_filepath_IsAbs(file) {
		return ""
	}
	return pkgman.Path_filepath_Dir(file)
}
