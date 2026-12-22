package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type closerFunc func() error

func (f closerFunc) Close() error { return f() }

// Lažni browser zapisuje argumente i radi dok ne dobije fajl „kraj“.
func fakeBrowser(t *testing.T) (dir string) {
	dir = t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\necho \"$@\" >> %[1]s/args\nwhile [ ! -e %[1]s/kraj ]; do sleep 0.05; done\n", dir)
	if err := os.WriteFile(filepath.Join(dir, "google-chrome"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return dir
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 100 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("nije se desilo: ", what)
}

func profiles(root string) int {
	dirs, _ := filepath.Glob(filepath.Join(root, "profil-*"))
	return len(dirs)
}

func TestOpenEuprava(t *testing.T) {
	bin, home := fakeBrowser(t), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	nss := filepath.Join(home, ".pki", "nssdb")
	if err := os.MkdirAll(nss, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nss, "pkcs11.txt"), []byte("library=\nname=NSS Internal PKCS #11 Module\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	closed := 0
	cards := NewCardService(false)
	s := &TokenService{cards: cards, smartbox: closerFunc(func() error { closed++; return nil })}

	for _, kind := range []Kind{KindNoReader, KindNoCard, KindNoService} {
		cards.state.Kind = kind
		if _, err := s.OpenEuprava(false); err == nil || closed != 0 {
			t.Errorf("%s: err=%v, closed=%d", kind, err, closed)
		}
	}
	cards.state.Kind = KindReady

	s.busy.Lock()
	if _, err := s.OpenEuprava(false); err == nil || closed != 0 {
		t.Errorf("usred potpisa: err=%v, closed=%d", err, closed)
	}
	s.busy.Unlock()

	if res, err := s.OpenEuprava(false); err != nil || res != (PortalResult{true, true, true}) || closed != 1 || s.Eporezi() {
		t.Fatalf("prvi put: %+v, %v, closed=%d", res, err, closed)
	}
	if res, err := s.OpenEuprava(true); err != nil || res != (PortalResult{Clean: true}) || closed != 1 {
		t.Fatalf("drugi put: %+v, %v, closed=%d", res, err, closed)
	}
	root := filepath.Join(home, ".cache", "racunbox-karta", "euprava")
	if n := profiles(root); n != 2 {
		t.Errorf("profila: %d, treba 2", n)
	}
	var lines []string
	waitFor(t, "oba pokretanja", func() bool {
		data, _ := os.ReadFile(filepath.Join(bin, "args"))
		lines = strings.Split(strings.TrimSpace(string(data)), "\n")
		return len(lines) == 2
	})
	all := strings.Join(lines, "\n")
	if !strings.Contains(all, " "+eupravaURL) || !strings.Contains(all, " "+eidRegisterURL) {
		t.Error("adrese: ", all)
	}
	os.WriteFile(filepath.Join(bin, "kraj"), nil, 0o600)
	waitFor(t, "brisanje profila", func() bool { return profiles(root) == 0 })
}

func TestRemoveOldProfiles(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-time.Hour)
	make := func(name, lock string, at time.Time) {
		dir := filepath.Join(root, name)
		os.Mkdir(dir, 0o700)
		if lock != "" {
			os.Symlink(lock, filepath.Join(dir, "SingletonLock"))
		}
		os.Chtimes(dir, at, at)
	}
	make("profil-radi", fmt.Sprintf("moj-racunar-%d", os.Getpid()), old)
	make("profil-ugasen", "moj-racunar-2147483646", old)
	make("profil-nov", "", time.Now())
	make("profil-star", "", old)
	make("tudje", "", old)
	removeOldProfiles(root)
	left, _ := filepath.Glob(filepath.Join(root, "*"))
	for i := range left {
		left[i] = filepath.Base(left[i])
	}
	if got := strings.Join(left, " "); got != "profil-nov profil-radi tudje" {
		t.Error("ostalo: ", got)
	}
}

// Sa pravim Chrome-om; pokreće se samo ručno.
func TestRealChrome(t *testing.T) {
	root := os.Getenv("PRAVI_CHROME")
	if root == "" {
		t.Skip("PRAVI_CHROME nije zadat")
	}
	if !openCleanIn(root, "about:blank") {
		t.Fatal("nije otvoren")
	}
	waitFor(t, "pokretanje", func() bool {
		l, _ := filepath.Glob(filepath.Join(root, "profil-*", "SingletonLock"))
		return len(l) == 1
	})
	time.Sleep(2 * time.Second)
	removeOldProfiles(root)
	if profiles(root) != 1 {
		t.Fatal("obrisan je profil koji se koristi")
	}
	l, _ := filepath.Glob(filepath.Join(root, "profil-*", "SingletonLock"))
	lock, _ := os.Readlink(l[0])
	t.Log("radi: ", lock)
	if err := os.WriteFile(filepath.Join(root, "pid"), []byte(lock[strings.LastIndex(lock, "-")+1:]), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(4 * time.Second)
	if profiles(root) != 0 {
		t.Fatal("profil je ostao posle gašenja")
	}
}
