package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ebfe/scard"
	"racunbox.rs/karta/internal/pkcs11"
)

const lockFile = "parent.lock"

func quitFirefox() *exec.Cmd { return exec.Command("taskkill", "/IM", "firefox.exe") }

// Razdvaja dva razloga zbog kojih modul ne radi: servis za kartice i putanju.
func TestModulePaths(t *testing.T) {
	ctx, err := scard.EstablishContext()
	t.Log("servis za kartice: ", err)
	if err == nil {
		readers, err := ctx.ListReaders()
		t.Log("čitači: ", readers, err)
		ctx.Release()
	}
	for _, name := range []string{"obican", "Đorđe Šćepanović Ž"} {
		path := filepath.Join(moduleDir(t), name, "modul.dll")
		os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, pkcs11Module, 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := pkcs11.LoadModules([]pkcs11.ModulePath{{Vendor: pkcs11.CardVendorMup, Path: path}})
		t.Log(name, ": ", len(loaded), err)
		pkcs11.Deinit()
	}
}
