package errman

import (
	"fetchhost/pkgs"
	"fetchhost/pkgs/core/models"
)

const appPrefix = "fetchhost"

// LevelSuccess sits between INFO and WARN.
const LevelSuccess pkgman.Log_slog_Level = 2

const timeLayout = "2006-01-02 15:04:05"

const bytesPerMB = 1_000_000

func levelName(l pkgman.Log_slog_Level) string {
	switch {
	case l < pkgman.Log_slog_LevelInfo:
		return "DEBUG"
	case l < LevelSuccess:
		return "INFO"
	case l < pkgman.Log_slog_LevelWarn:
		return "SUCCESS"
	case l < pkgman.Log_slog_LevelError:
		return "WARN"
	default:
		return "ERROR"
	}
}

// Logger writes to the console and a log file. Safe for concurrent use.
// DEBUG goes to stdout, INFO and SUCCESS to stdout and file,
// WARN and ERROR to stderr and file.
type Logger struct {
	mu     pkgman.Sync_Mutex
	stdout pkgman.IO_Writer
	stderr pkgman.IO_Writer
	debug  bool
	file   *rotatingFile
}

// New makes a console-only logger.
func New(stdout, stderr pkgman.IO_Writer) *Logger {
	return &Logger{stdout: stdout, stderr: stderr}
}

// SetDebug turns debug output on or off.
func (l *Logger) SetDebug(on bool) {
	l.mu.Lock()
	l.debug = on
	l.mu.Unlock()
}

// AttachFile starts logging to path, keeping `keep` old files of maxMB each.
func (l *Logger) AttachFile(path string, maxMB, keep int) *models.AppError {
	if maxMB < 1 || keep < 0 {
		return models.NewAppError("boot.config_invalid", pkgman.Errors_New("log rotation settings out of range")).
			With("file", "fetchhost.conf")
	}
	rf, err := openRotating(path, int64(maxMB)*bytesPerMB, keep)
	if err != nil {
		return models.NewAppError("boot.permissions", err).With("path", path)
	}
	l.mu.Lock()
	old := l.file
	l.file = rf
	l.mu.Unlock()
	if old != nil {
		old.close()
	}
	return nil
}

// Close closes the log file.
func (l *Logger) Close() {
	l.mu.Lock()
	f := l.file
	l.file = nil
	l.mu.Unlock()
	if f != nil {
		f.close()
	}
}

// Enabled implements slog.Handler.
func (l *Logger) Enabled(_ pkgman.Context_Context, level pkgman.Log_slog_Level) bool {
	if level >= pkgman.Log_slog_LevelInfo {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.debug
}

// Handle implements slog.Handler. Attributes are added as key=value.
func (l *Logger) Handle(_ pkgman.Context_Context, r pkgman.Log_slog_Record) error {
	msg := r.Message
	r.Attrs(func(a pkgman.Log_slog_Attr) bool {
		msg += " " + a.Key + "=" + a.Value.String()
		return true
	})
	l.write(r.Level, frameOf(r.PC), "", msg, r.Time)
	return nil
}

// WithAttrs implements slog.Handler.
func (l *Logger) WithAttrs(attrs []pkgman.Log_slog_Attr) pkgman.Log_slog_Handler {
	return &attrHandler{l: l, attrs: attrs}
}

// WithGroup implements slog.Handler. Groups are ignored.
func (l *Logger) WithGroup(string) pkgman.Log_slog_Handler { return l }

// Slog returns a *slog.Logger that uses this Logger.
func (l *Logger) Slog() *pkgman.Log_slog_Logger { return pkgman.Log_slog_New(l) }

type attrHandler struct {
	l     *Logger
	attrs []pkgman.Log_slog_Attr
}

func (h *attrHandler) Enabled(ctx pkgman.Context_Context, level pkgman.Log_slog_Level) bool {
	return h.l.Enabled(ctx, level)
}

func (h *attrHandler) Handle(ctx pkgman.Context_Context, r pkgman.Log_slog_Record) error {
	r = r.Clone()
	r.AddAttrs(h.attrs...)
	return h.l.Handle(ctx, r)
}

func (h *attrHandler) WithAttrs(attrs []pkgman.Log_slog_Attr) pkgman.Log_slog_Handler {
	all := append(append([]pkgman.Log_slog_Attr{}, h.attrs...), attrs...)
	return &attrHandler{l: h.l, attrs: all}
}

func (h *attrHandler) WithGroup(string) pkgman.Log_slog_Handler { return h }

// Level helpers.
func (l *Logger) Debug(msg string)   { l.logAt(pkgman.Log_slog_LevelDebug, "", msg, 1) }
func (l *Logger) Info(msg string)    { l.logAt(pkgman.Log_slog_LevelInfo, "", msg, 1) }
func (l *Logger) Success(msg string) { l.logAt(LevelSuccess, "", msg, 1) }
func (l *Logger) Warn(msg string)    { l.logAt(pkgman.Log_slog_LevelWarn, "", msg, 1) }
func (l *Logger) Error(msg string)   { l.logAt(pkgman.Log_slog_LevelError, "", msg, 1) }

// logAt logs msg. depth picks the caller frame; module overrides the caller's.
func (l *Logger) logAt(level pkgman.Log_slog_Level, module, msg string, depth int) {
	if !l.Enabled(pkgman.Context_Background(), level) {
		return
	}
	var pcs [1]uintptr
	pkgman.Runtime_Callers(2+depth, pcs[:])
	l.write(level, frameOf(pcs[0]), module, msg, pkgman.Time_Now())
}

func (l *Logger) write(level pkgman.Log_slog_Level, fr pkgman.Runtime_Frame, module, msg string, t pkgman.Time_Time) {
	name := levelName(level)
	pkg, fn := splitFunc(fr.Function)
	if module == "" {
		module = pkg
	}
	head := "[" + appPrefix + ": " + name + "] "

	l.mu.Lock()
	defer l.mu.Unlock()

	switch {
	case level < pkgman.Log_slog_LevelInfo:
		if !l.debug {
			return
		}
		pkgman.Fmt_Fprintf(l.stdout, "%sfile: %s | module: %s | func: %s | line: %d | msg: %s\n",
			head, pkgman.Path_filepath_Base(fr.File), module, fn, fr.Line, msg)
	case level < pkgman.Log_slog_LevelWarn:
		pkgman.Fmt_Fprintln(l.stdout, head+msg)
		l.toFile(t.Format(timeLayout) + " " + head + msg + "\n")
	default:
		pkgman.Fmt_Fprintln(l.stderr, head+msg)
		l.toFile(t.Format(timeLayout) + " " + head + "(" + module + ") " + msg + "\n")
	}
}

// InfoToFile logs an INFO line to the log file only, and prints nothing.
func (l *Logger) InfoToFile(msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.toFile(pkgman.Time_Now().Format(timeLayout) + " [" + appPrefix + ": INFO] " + msg + "\n")
}

// toFile writes a line to the log file. On failure the file is dropped.
// The caller holds l.mu.
func (l *Logger) toFile(line string) {
	if l.file == nil {
		return
	}
	if err := l.file.write([]byte(line)); err != nil {
		l.file.close()
		l.file = nil
		pkgman.Fmt_Fprintln(l.stderr, "["+appPrefix+": WARN] log file disabled: "+err.Error())
	}
}

func frameOf(pc uintptr) pkgman.Runtime_Frame {
	if pc == 0 {
		return pkgman.Runtime_Frame{}
	}
	fr, _ := pkgman.Runtime_CallersFrames([]uintptr{pc}).Next()
	return fr
}

// splitFunc splits "path/pkg.Func" into "pkg" and "Func".
func splitFunc(full string) (pkg, fn string) {
	last := full
	if i := pkgman.Strings_LastIndexByte(full, '/'); i >= 0 {
		last = full[i+1:]
	}
	if i := pkgman.Strings_IndexByte(last, '.'); i >= 0 {
		return last[:i], last[i+1:]
	}
	return last, ""
}
