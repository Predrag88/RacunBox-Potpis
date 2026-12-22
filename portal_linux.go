package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Browseri koji čitaju ~/.pki/nssdb. Snap i Flatpak verzije ne vide karticu.
var cleanBrowsers = []string{"google-chrome", "google-chrome-stable", "chromium", "brave-browser", "microsoft-edge", "microsoft-edge-stable", "vivaldi"}

// openClean otvara stranu u novom procesu Chrome-a sa praznim profilom. Chrome
// do gašenja pamti da je izbor sertifikata otkazan i više ga ne nudi, a svež
// proces to ne zna. Podešavanje kartice je zajedničko za sve profile.
func openClean(url string) bool {
	cache, err := os.UserCacheDir()
	if err != nil {
		return false
	}
	return openCleanIn(filepath.Join(cache, "racunbox-karta", "euprava"), url)
}

func openCleanIn(root, url string) bool {
	browser := findCleanBrowser()
	if browser == "" {
		return false
	}
	removeOldProfiles(root)
	if err := os.MkdirAll(root, 0o700); err != nil {
		log.Print("profil za eUpravu: ", err)
		return false
	}
	profile, err := os.MkdirTemp(root, "profil-")
	if err != nil {
		log.Print("profil za eUpravu: ", err)
		return false
	}
	cmd := exec.Command(browser, "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check", "--password-store=basic", "--new-window", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // prozor ostaje i kad se aplikacija zatvori
	if err := cmd.Start(); err != nil {
		log.Print("pokretanje browsera: ", err)
		os.RemoveAll(profile)
		return false
	}
	go func() {
		cmd.Wait()
		// Sesija ne ostaje na disku. Pomoćni procesi Chrome-a upisuju još malo
		// posle gašenja, pa se brisanje ponavlja.
		for range 4 {
			os.RemoveAll(profile)
			time.Sleep(500 * time.Millisecond)
		}
	}()
	return true
}

func findCleanBrowser() string {
	for _, name := range cleanBrowsers {
		path, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil || strings.Contains(path, "/snap/") || strings.HasSuffix(real, "/snap") {
			continue
		}
		return path
	}
	return ""
}

// removeOldProfiles briše profile koji su ostali kad je aplikacija zatvorena
// pre browsera. Profil koji neki browser još koristi ostaje.
func removeOldProfiles(root string) {
	dirs, _ := filepath.Glob(filepath.Join(root, "profil-*"))
	for _, dir := range dirs {
		if !profileInUse(dir) {
			os.RemoveAll(dir)
		}
	}
}

func profileInUse(dir string) bool {
	// Chrome pravi SingletonLock kao link na „računar-PID“.
	lock, err := os.Readlink(filepath.Join(dir, "SingletonLock"))
	if err != nil {
		info, err := os.Stat(dir)
		return err == nil && time.Since(info.ModTime()) < time.Minute // tek se pokreće
	}
	pid, err := strconv.Atoi(lock[strings.LastIndex(lock, "-")+1:])
	if err != nil || pid <= 0 {
		return true
	}
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
