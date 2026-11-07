package exception

import "errors"

var ErrUserNotFound = errors.New("user not found")
var ErrParamError = errors.New("param error")
var ErrInternalError = errors.New("internal error")
