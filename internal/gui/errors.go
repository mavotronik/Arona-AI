package gui

import "errors"

// ErrUnavailable is returned when the binary was built without GUI support.
var ErrUnavailable = errors.New("окно недоступно: пересоберите с -tags gui")