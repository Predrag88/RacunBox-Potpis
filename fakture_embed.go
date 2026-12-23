//go:build (linux || darwin) && cgo

package main

/*
#cgo linux pkg-config: gtk4 webkitgtk-6.0
#cgo darwin CFLAGS: -fobjc-arc
#cgo darwin LDFLAGS: -framework Cocoa -framework WebKit -framework QuartzCore
#include <stdlib.h>
#include "fakture.h"
*/
import "C"

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

var homeCallback atomic.Pointer[func()]

//export faktureHome
func faktureHome() {
	if f := homeCallback.Load(); f != nil {
		go (*f)()
	}
}

func faktureDir(base string) string { return filepath.Join(base, "racunbox-karta", "racunbox.rs") }

// accountPath vraća putanju prve strane naloga, ili "" ako korisnik nije prijavljen.
func accountPath() string {
	config, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	path, err := os.ReadFile(filepath.Join(faktureDir(config), "pocetna"))
	if err != nil || len(path) < 2 || path[0] != '/' {
		return ""
	}
	return string(path)
}

// showFakture prikazuje sajt u prozoru aplikacije. Bez load ostaje strana koja
// je već otvorena. Funkcija home se poziva kad
// se korisnik vrati na početni ekran.
func showFakture(window *application.WebviewWindow, url string, load, dark bool, home func()) error {
	config, err1 := os.UserConfigDir()
	cache, err2 := os.UserCacheDir()
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	// Prijava na sajt se čuva samo za ovog korisnika računara.
	data := faktureDir(config)
	cache = faktureDir(cache)
	if err := errors.Join(os.MkdirAll(data, 0o700), os.MkdirAll(cache, 0o700)); err != nil {
		return err
	}
	homeCallback.Store(&home)

	cData, cCache, cURL := C.CString(data), C.CString(cache), C.CString(url)
	defer func() {
		for _, p := range []*C.char{cData, cCache, cURL} {
			C.free(unsafe.Pointer(p))
		}
	}()
	flag := func(b bool) C.int {
		if b {
			return 1
		}
		return 0
	}
	ok := false
	application.InvokeSync(func() {
		ok = C.fakture_show(window.NativeWindow(), cData, cCache, cURL, flag(load), flag(dark)) != 0
	})
	if !ok {
		return errors.New("prozor nije spreman")
	}
	return nil
}

func siteAction(string) {} // traka je ovde deo prozora
