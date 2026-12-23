package main

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

func detach(*exec.Cmd) {} // na Windows-u browser i inače ostaje otvoren

// findProgram čita gde je program upisan pri instalaciji, a zatim gleda uobičajene foldere.
func findProgram(exe, folder string) string {
	key := `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\` + exe
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		path, _, err := k.GetStringValue("")
		k.Close()
		if path = strings.Trim(path, `"`); err == nil && isFile(path) {
			return path
		}
	}
	for _, dir := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")} {
		if path := filepath.Join(dir, folder, exe); dir != "" && isFile(path) {
			return path
		}
	}
	return ""
}

func findFirefox() string { return findProgram("firefox.exe", "Mozilla Firefox") }

// findChrome: Chrome, a bez njega Edge, koji ima svaki Windows 10 i 11.
func findChrome() string {
	if path := findProgram("chrome.exe", `Google\Chrome\Application`); path != "" {
		return path
	}
	return findProgram("msedge.exe", `Microsoft\Edge\Application`)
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

// profileInUse: dok rade, Firefox drži parent.lock, a Chrome i Edge lockfile
// otvoren samo za sebe.
func profileInUse(dir string) bool {
	found := false
	for _, name := range []string{"parent.lock", "lockfile"} {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_RDWR, 0)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return true
		}
		f.Close()
		found = true
	}
	return !found && justCreated(dir)
}

// preparePortal: drajver (packaging/windows/kartica) predaje sertifikat Windows-u,
// pa rade Chrome i Edge. Ako to ne uspe, ostaje Firefox.
func preparePortal(b *browserSetup) (bool, error) {
	if err := addIssuers(); err != nil {
		log.Print(err)
	}
	if findChrome() == "" {
		return prepareFirefox(b)
	}
	if cardInWindows() {
		return false, nil
	}
	installed := false
	if !driverInstalled() {
		if err := installDriver(); err != nil {
			log.Print("drajver za karticu: ", err)
			if findFirefox() != "" {
				return prepareFirefox(b)
			}
			return false, errors.New("Za prijavu u Chrome-u ili Edge-u potreban je drajver za karticu. Kliknite ponovo i na pitanje Windows-a odgovorite sa „Yes“ („Da“).")
		}
		installed = true
	}
	for range 40 { // Windows čita sertifikat tek kad je kartica ubačena
		if cardInWindows() {
			return false, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !installed && findFirefox() != "" {
		return prepareFirefox(b)
	}
	return false, errors.New("Windows još ne vidi sertifikat. Izvadite karticu, ubacite je ponovo, sačekajte nekoliko sekundi i kliknite još jednom. Ako ni tada ne radi, na kartici možda nema sertifikata: upisuje se u policijskoj stanici.")
}

// openClean otvara Chrome ili Edge sa praznim profilom, jer u starom prozoru
// pamte otkazan izbor sertifikata.
func openClean(url string) bool {
	browser, cache := findChrome(), ""
	if dir, err := os.UserCacheDir(); err == nil {
		cache = dir
	}
	if browser == "" || cache == "" || !cardInWindows() {
		return openFirefox(url)
	}
	return startClean(filepath.Join(cache, "racunbox-karta", "euprava"), func(profile string) (*exec.Cmd, error) {
		return exec.Command(browser, "--user-data-dir="+profile, "--no-first-run", "--no-default-browser-check", "--disable-background-mode", "--new-window", url), nil
	})
}

func openForEporezi(string) bool { return false } // svi browseri rade sa ePorezima
