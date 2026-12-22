package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"racunbox.rs/karta/internal/pkcs11"
)

// Ugrađeni modul mora da se učita na ovoj verziji sistema i procesoru.
func TestModuleLoads(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path, err := installModule()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, "Library/Application Support/racunbox-karta/libsrb-id-pkcs11.dylib") {
		t.Error("putanja: ", path)
	}
	if loaded, err := pkcs11.LoadModules([]pkcs11.ModulePath{{Vendor: pkcs11.CardVendorMup, Path: path}}); len(loaded) != 1 {
		t.Fatal(err)
	}
	defer pkcs11.Deinit()
	session, err := pkcs11.GetPkcsSession(pkcs11.CardVendorMup)
	if err != nil {
		t.Fatal(err)
	}
	slots, _, err := session.ListSlots()
	t.Log("čitači sa karticom: ", slots, err)
}

func TestWriteFirefoxProfile(t *testing.T) {
	if home := os.Getenv("FIREFOX_HOME"); home != "" { // profil posle proverava test/firefox.py
		t.Setenv("HOME", home)
	} else {
		t.Setenv("HOME", t.TempDir())
	}
	dir := os.Getenv("FIREFOX_PROFILE")
	if dir == "" {
		dir = t.TempDir()
	}
	setup, err := newBrowserSetup()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := installModule(); err != nil {
		t.Fatal(err)
	}
	if err := writeFirefoxProfile(dir, setup); err != nil {
		t.Fatal(err)
	}
	text, _ := os.ReadFile(filepath.Join(dir, "pkcs11.txt"))
	if !hasModule(string(text), setup.modulePath()) || !strings.Contains(string(text), "configdir='sql:"+dir+"'") {
		t.Errorf("pkcs11.txt:\n%s", text)
	}
}

func TestProfileInUse(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-time.Hour)
	for _, name := range []string{"profil-star", "profil-ugasen", "profil-nov", "tudje"} {
		os.Mkdir(filepath.Join(root, name), 0o700)
	}
	os.WriteFile(filepath.Join(root, "profil-ugasen", ".parentlock"), nil, 0o600)
	os.Chtimes(filepath.Join(root, "profil-star"), old, old)
	removeOldProfiles(root)
	left, _ := filepath.Glob(filepath.Join(root, "*"))
	if len(left) != 2 {
		t.Error("ostalo: ", left)
	}
	// Zaključavanje vidi samo drugi proces, pa se ovde proverava samo poziv.
	f, _ := os.Create(filepath.Join(root, "profil-nov", ".parentlock"))
	defer f.Close()
	if err := syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &syscall.Flock_t{Type: syscall.F_WRLCK}); err != nil {
		t.Fatal(err)
	}
}
