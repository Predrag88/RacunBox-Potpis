package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework Security
#include "kartica_darwin.h"
*/
import "C"

import (
	_ "embed"
	"errors"
	"log"
	"os/exec"
	"strconv"
	"time"
	"unsafe"
)

// Sertifikati izdavaoca lične karte (MUP), javni.
//
//go:embed module/mup-root.der
var mupRoot []byte

//go:embed module/mup-gradjani.der
var mupGradjani []byte

func cardInKeychain() bool { return C.karticaVidljiva() == 1 }

func addIssuers() error {
	for _, der := range [][]byte{mupRoot, mupGradjani} {
		if status := C.karticaIzdavalac(unsafe.Pointer(&der[0]), C.int(len(der))); status != 0 {
			return errors.New("sertifikat MUP-a nije dodat u Keychain (" + strconv.Itoa(int(status)) + ")")
		}
	}
	return nil
}

// preparePortal: dodatak u aplikaciji (packaging/mac/kartica) predaje sertifikat
// macOS-u, pa rade Safari i Chrome. Ako ga macOS ne prihvati, ostaje Firefox.
func preparePortal(setup *browserSetup) (bool, error) {
	if err := addIssuers(); err != nil {
		log.Print(err)
	}
	for range 20 { // dodatak čita karticu tek kad je ubačena
		if cardInKeychain() {
			return false, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	if findFirefox() == "" {
		return false, errors.New("macOS još ne vidi sertifikat. Izvadite karticu, ubacite je ponovo i pokušajte još jednom. Aplikacija mora da bude u folderu Applications. Ako ni tada ne radi, instalirajte Firefox sa mozilla.org/firefox.")
	}
	return prepareFirefox(setup)
}

// openClean otvara browser koji korisnik inače koristi, a Firefox samo ako macOS
// ne vidi karticu.
func openClean(url string) bool {
	if cardInKeychain() {
		return exec.Command("/usr/bin/open", url).Run() == nil
	}
	return openFirefox(url)
}
