package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// findApp traži program u folderima Applications.
func findApp(names ...string) string {
	home, _ := os.UserHomeDir()
	for _, name := range names {
		for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
			if path := filepath.Join(dir, name+".app"); isDir(path) {
				return path
			}
		}
	}
	return ""
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func findFirefox() string { return findApp("Firefox", "Firefox Developer Edition") }

// firefoxCommand: „open“ dovodi prozor ispred aplikacije i čeka da se Firefox zatvori.
func firefoxCommand(app, profile, url string) *exec.Cmd {
	return exec.Command("/usr/bin/open", "-n", "-W", "-a", app, "--args", "-no-remote", "-profile", profile, url)
}

// profileInUse: Firefox drži .parentlock zaključan dok radi.
func profileInUse(dir string) bool {
	f, err := os.Open(filepath.Join(dir, ".parentlock"))
	if err != nil {
		return justCreated(dir)
	}
	defer f.Close()
	lock := syscall.Flock_t{Type: syscall.F_WRLCK}
	err = syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &lock)
	return err != nil || lock.Type != syscall.F_UNLCK
}

// openForEporezi otvara ePoreze u browseru koji sme da se poveže sa zamenom za
// SmartBox na ovom računaru.
func openForEporezi(url string) bool {
	app := findApp("Google Chrome", "Firefox", "Microsoft Edge", "Brave Browser")
	return app != "" && exec.Command("/usr/bin/open", "-a", app, url).Run() == nil
}
