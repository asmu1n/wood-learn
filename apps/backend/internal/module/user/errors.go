package user

import "errors"

var (
	ErrInvalidLoginCode = errors.New("invalid WeChat login code")
	ErrLoginUnavailable = errors.New("WeChat login is unavailable")
)
