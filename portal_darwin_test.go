package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

const lockFile = ".parentlock"

func quitFirefox() *exec.Cmd {
	return exec.Command("osascript", "-e", `tell application "Firefox" to quit`)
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
