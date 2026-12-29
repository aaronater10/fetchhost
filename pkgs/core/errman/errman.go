// Package errman handles logging and error messages. Never log secrets.
package errman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

// std is the shared logger.
var std = New(pkgman.OS_Stdout, pkgman.OS_Stderr)

// Default returns the shared logger.
func Default() *Logger { return std }

// SetDebug turns debug output on or off.
func SetDebug(on bool) { std.SetDebug(on) }

// AttachFile starts logging to a file.
func AttachFile(path string, maxMB, keep int) *models.AppError {
	return std.AttachFile(path, maxMB, keep)
}

// Close closes the log file.
func Close() { std.Close() }

func Debug(msg string) { std.logAt(pkgman.Log_slog_LevelDebug, "", msg, 1) }
func Info(msg string)  { std.logAt(pkgman.Log_slog_LevelInfo, "", msg, 1) }

// InfoToFile logs to the log file only, and prints nothing.
func InfoToFile(msg string) { std.InfoToFile(msg) }

func Success(msg string) { std.logAt(LevelSuccess, "", msg, 1) }
func Warn(msg string)    { std.logAt(pkgman.Log_slog_LevelWarn, "", msg, 1) }
func Error(msg string)   { std.logAt(pkgman.Log_slog_LevelError, "", msg, 1) }

// Report logs an error and returns its exit code. Only main calls it.
func Report(err error) int {
	if err == nil {
		return models.ExitOK
	}
	ae := asAppError(err)
	std.logAt(pkgman.Log_slog_LevelError, moduleOf(ae.ID), Text(ae), 1)
	if ae.ExitCode == models.ExitOK {
		return models.ExitError
	}
	return ae.ExitCode
}

// HostError logs a host error, with a [host] prefix in multi-host runs.
func HostError(target models.Target, isMulti bool, err error) {
	if err == nil {
		return
	}
	ae := asAppError(err)
	line := Text(ae)
	if isMulti {
		line = "[" + target.Label() + "] " + line
	}
	std.logAt(pkgman.Log_slog_LevelError, moduleOf(ae.ID), line, 1)
}

// Inline returns "[fetchhost: title] parts" for command output.
func Inline(title string, parts ...string) string {
	return "[" + appPrefix + ": " + title + "] " + pkgman.Strings_Join(parts, "")
}

// Text returns "Title: Msg (cause)".
func Text(e *models.AppError) string {
	Resolve(e)
	s := e.Msg
	if e.Title != "" {
		s = e.Title + ": " + e.Msg
	}
	if e.Cause != nil {
		s += " (" + e.Cause.Error() + ")"
	}
	return s
}

func asAppError(err error) *models.AppError {
	var ae *models.AppError
	if pkgman.Errors_As(err, &ae) && ae != nil {
		return ae
	}
	return models.NewAppError(internalID, err)
}

// moduleOf returns the package part of an ID ("dbman.x" -> "dbman").
func moduleOf(id string) string {
	if _, _, ok := Lookup(id); !ok {
		return "errman"
	}
	if i := pkgman.Strings_IndexByte(id, '.'); i > 0 {
		return id[:i]
	}
	return id
}
