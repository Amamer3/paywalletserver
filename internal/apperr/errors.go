package apperr

import "fmt"

type Error struct {
	Status  int
	Message string
	Code    string
}

func (e *Error) Error() string {
	return e.Message
}

func New(status int, message string) *Error {
	return &Error{Status: status, Message: message}
}

func NewCode(status int, message, code string) *Error {
	return &Error{Status: status, Message: message, Code: code}
}

func Wrap(status int, message string, err error) *Error {
	return &Error{Status: status, Message: fmt.Sprintf("%s: %v", message, err)}
}
