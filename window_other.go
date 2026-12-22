//go:build !linux || !cgo

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func setWindowBackground(application.RGBA) {}
