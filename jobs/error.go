package jobs

import "errors"

type permanentError struct {
	msg string
}

func (e permanentError) Error() string {
	return e.msg
}

var errStepSkipped = errors.New("step skipped")
