package main

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

const openscModule = "/usr/share/p11-kit/modules/opensc.module"

const p11kitConfig = `# Napravio RačunBox: WebKit bi pri svakoj novoj vezi sa internetom pretraživao
# i karticu u čitaču, pa bi se sajtovi otvarali sporo. Fajl sme da se obriše.
disable-in: WebKitNetworkProcess
`

// speedUpWebKit isključuje OpenSC u mrežnom procesu WebKit-a. Mora da se pozove
// pre pravljenja prozora. Čitanje kartice, potpis i browseri ne koriste taj proces.
func speedUpWebKit() {
	dir, err := os.UserConfigDir()
	if err == nil {
		err = writeP11kitConfig(openscModule, filepath.Join(dir, "pkcs11", "modules", "opensc.module"))
	}
	if err != nil {
		log.Print("podešavanje p11-kit: ", err) // sajt radi i bez ovoga, samo sporije
	}
}

// writeP11kitConfig ne dira podešavanje koje već postoji.
func writeP11kitConfig(system, user string) error {
	if _, err := os.Stat(system); errors.Is(err, fs.ErrNotExist) {
		return nil // OpenSC nije instaliran
	}
	if _, err := os.Lstat(user); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(user), 0o755); err != nil {
		return err
	}
	return replaceFile(user, []byte(p11kitConfig), 0o644)
}
