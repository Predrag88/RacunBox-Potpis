//go:build darwin || windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ebfe/scard"
	"racunbox.rs/karta/internal/pkcs11"
)

// setHome postavlja folder korisnika sa našim slovima, kakav može da bude i pravi.
func setHome(t *testing.T, dir string) {
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("LocalAppData", filepath.Join(dir, "AppData", "Local"))
}

// moduleDir: Windows ne dozvoljava brisanje učitanog modula, pa se folder ne briše.
func moduleDir(t *testing.T) string {
	dir, err := os.MkdirTemp("", "modul")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// Ugrađeni modul mora da se učita na ovoj verziji sistema i procesoru.
func TestModuleLoads(t *testing.T) {
	setHome(t, filepath.Join(moduleDir(t), "Đorđe Šćepanović Ž"))
	path, err := installModule()
	if err != nil {
		t.Fatal(err)
	}
	t.Log("modul: ", path)
	if loaded, err := pkcs11.LoadModules([]pkcs11.ModulePath{{Vendor: pkcs11.CardVendorMup, Path: path}}); len(loaded) != 1 {
		if runtime.GOOS == "windows" && strings.Contains(err.Error(), "CKR_FUNCTION_FAILED") {
			if ctx, scErr := scard.EstablishContext(); scErr != nil {
				t.Skip("na ovom računaru nema servisa za kartice: ", scErr)
			} else {
				ctx.Release()
			}
		}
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
		setHome(t, home)
	} else {
		setHome(t, t.TempDir())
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
	if !hasModule(string(text), setup.modulePath()) || !strings.Contains(string(text), "configdir='sql:"+filepath.ToSlash(dir)+"'") {
		t.Errorf("pkcs11.txt:\n%s", text)
	}
}

// Sa pravim Firefox-om, kroz „open“ kao u aplikaciji; pokreće se samo na zahtev.
func TestRealFirefox(t *testing.T) {
	if os.Getenv("PRAVI_FIREFOX") == "" {
		t.Skip("PRAVI_FIREFOX nije zadat")
	}
	if _, err := prepareFirefox(nil); err != nil {
		t.Fatal(err)
	}
	if !openFirefox("about:blank") {
		t.Fatal("nije otvoren")
	}
	cache, _ := os.UserCacheDir()
	root := filepath.Join(cache, "racunbox-karta", "euprava")
	count := func(name string) int {
		list, _ := filepath.Glob(filepath.Join(root, "profil-*", name))
		return len(list)
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for range 120 {
			if ok() {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatal("nije se desilo: ", what)
	}
	wait("pokretanje", func() bool { return count(lockFile) == 1 })
	time.Sleep(4 * time.Second)
	dirs, _ := filepath.Glob(filepath.Join(root, "profil-*"))
	old := time.Now().Add(-time.Hour)
	os.Chtimes(dirs[0], old, old)
	if !profileInUse(dirs[0]) {
		t.Error("profil koji Firefox koristi mora da ostane")
	}
	t.Log(quitFirefox().Run())
	wait("brisanje profila", func() bool { return count("") == 0 })
}
