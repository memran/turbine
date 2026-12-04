package turbine

import "errors"

var (
	ErrNotFound           = errors.New("not found")
	ErrUnauthorized       = errors.New("unauthorized")
	ErrForbidden          = errors.New("forbidden")
	ErrValidation         = errors.New("validation error")
	ErrInternalServer     = errors.New("internal server error")
	ErrServiceUnavailable = errors.New("service unavailable")
	ErrDatabase           = errors.New("database error")
	ErrCache              = errors.New("cache error")
	ErrQueue              = errors.New("queue error")
	ErrLua                = errors.New("lua error")
	ErrConfig             = errors.New("configuration error")
	ErrTemplate           = errors.New("template error")
	ErrAI                 = errors.New("ai gateway error")
	ErrEvent              = errors.New("event error")
	ErrScheduler          = errors.New("scheduler error")
)

type ErrorWithCode struct {
	Err     error
	Code    int
	Message string
}

func (e *ErrorWithCode) Error() string {
	return e.Message
}

func (e *ErrorWithCode) Unwrap() error {
	return e.Err
}

func NewError(err error, code int, message string) *ErrorWithCode {
	return &ErrorWithCode{
		Err:     err,
		Code:    code,
		Message: message,
	}
}
