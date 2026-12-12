package models

// AppError is the app's error type. ID is a message catalog key.
// Args fill {name} placeholders. Never put secrets in Args.
type AppError struct {
	ID       string
	Title    string
	Msg      string
	Args     map[string]string
	ExitCode int
	Cause    error
}

// NewAppError makes an error for a catalog ID. cause may be nil.
func NewAppError(id string, cause error) *AppError {
	return &AppError{ID: id, ExitCode: ExitError, Cause: cause}
}

// With adds a named argument.
func (e *AppError) With(name, value string) *AppError {
	if e.Args == nil {
		e.Args = make(map[string]string)
	}
	e.Args[name] = value
	return e
}

func (e *AppError) Error() string {
	var s string
	switch {
	case e.Title != "" && e.Msg != "":
		s = e.Title + ": " + e.Msg
	case e.Title != "":
		s = e.Title
	case e.Msg != "":
		s = e.Msg
	default:
		s = e.ID
	}
	if e.Cause != nil {
		s += ": " + e.Cause.Error()
	}
	return s
}

func (e *AppError) Unwrap() error {
	return e.Cause
}
