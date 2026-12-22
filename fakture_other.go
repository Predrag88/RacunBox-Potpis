//go:build !((linux || darwin) && cgo)

package main

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func accountPath() string { return "" }

func showFakture(*application.WebviewWindow, string, bool, bool, func()) error {
	return errors.ErrUnsupported
}
