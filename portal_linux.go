package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Browseri koji čitaju ~/.pki/nssdb. Snap i Flatpak verzije ne vide karticu.
var cleanBrowsers = []string{"google-chrome", "google-chrome-stable", "chromium", "brave-browser", "microsoft-edge", "microsoft-edge-stable", "vivaldi"}

func preparePortal(b *browserSetup) (bool, error) { return b.ensure() }

func openForEporezi(string) bool { return false }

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
	return startClean(root, func(profile string) (*exec.Cmd, error) {
		return exec.Command(browser, "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check", "--password-store=basic", "--new-window", url), nil
	})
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

func profileInUse(dir string) bool {
	// Chrome pravi SingletonLock kao link na „računar-PID“.
	lock, err := os.Readlink(filepath.Join(dir, "SingletonLock"))
	if err != nil {
		return justCreated(dir)
	}
	pid, err := strconv.Atoi(lock[strings.LastIndex(lock, "-")+1:])
	if err != nil || pid <= 0 {
		return true
	}
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
