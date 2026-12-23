package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

func detach(*exec.Cmd) {} // na Windows-u browser i inače ostaje otvoren

// findFirefox čita gde je Firefox upisan pri instalaciji.
func findFirefox() string {
	const key = `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\firefox.exe`
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		path, _, err := k.GetStringValue("")
		k.Close()
		if err == nil && isFile(path) {
			return path
		}
	}
	for _, dir := range []string{os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		if path := filepath.Join(dir, "Mozilla Firefox", "firefox.exe"); dir != "" && isFile(path) {
			return path
		}
	}
	return ""
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// firefoxCommand: bez -wait-for-browser prvi proces odmah završi, a profil bi
// bio obrisan dok Firefox još radi.
func firefoxCommand(firefox, profile, url string) *exec.Cmd {
	return exec.Command(firefox, "-wait-for-browser", "-no-remote", "-profile", profile, url)
}

// profileInUse: Firefox drži parent.lock otvoren samo za sebe dok radi.
func profileInUse(dir string) bool {
	f, err := os.OpenFile(filepath.Join(dir, "parent.lock"), os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return justCreated(dir)
	}
	if err != nil {
		return true
	}
	f.Close()
	return false
}

func preparePortal(b *browserSetup) (bool, error) { return prepareFirefox(b) }

func openClean(url string) bool { return openFirefox(url) }

func openForEporezi(string) bool { return false } // svi browseri rade sa ePorezima
