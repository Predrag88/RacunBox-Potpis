package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const moduleName = "srb-id-pkcs11"

// Browser je jedna baza sertifikata (NSS) koju koristi neki browser.
type Browser struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	config  string // putanja do pkcs11.txt
}

type BrowserStatus struct {
	Supported bool      `json:"supported"`
	Browsers  []Browser `json:"browsers"`
}

// browserSetup upisuje PKCS#11 modul u podešavanja browsera. Radi samo u
// folderu korisnika, isto što bi uradio alat modutil.
type browserSetup struct {
	home, dataHome string
	module         []byte
}

func newBrowserSetup() (*browserSetup, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	data := os.Getenv("XDG_DATA_HOME")
	switch runtime.GOOS {
	case "darwin":
		data = filepath.Join(home, "Library", "Application Support")
	case "windows":
		if data, err = os.UserCacheDir(); err != nil { // AppData\Local
			return nil, err
		}
	}
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	return &browserSetup{home: home, dataHome: data, module: pkcs11Module}, nil
}

func (b *browserSetup) modulePath() string {
	name := "libsrb-id-pkcs11.so"
	switch runtime.GOOS {
	case "darwin":
		name = "libsrb-id-pkcs11.dylib"
	case "windows":
		name = "srb-id-pkcs11.dll"
	}
	return filepath.Join(b.dataHome, "racunbox-karta", name)
}

func (b *browserSetup) status() (BrowserStatus, error) {
	st := BrowserStatus{Supported: len(b.module) > 0, Browsers: []Browser{}}
	if !st.Supported {
		return st, nil
	}
	for _, c := range []struct{ name, pattern string }{
		{"Chrome i srodni browseri", filepath.Join(b.home, ".pki", "nssdb")},
		{"Chrome i srodni browseri", filepath.Join(b.dataHome, "pki", "nssdb")},
		{"Firefox", filepath.Join(b.home, ".mozilla", "firefox", "*")},
		{"Firefox", filepath.Join(b.home, ".config", "mozilla", "firefox", "*")},
		{"Firefox", filepath.Join(b.home, "Library", "Application Support", "Firefox", "Profiles", "*")}, // macOS
		{"Firefox", filepath.Join(b.home, "AppData", "Roaming", "Mozilla", "Firefox", "Profiles", "*")},  // Windows
	} {
		files, err := filepath.Glob(filepath.Join(c.pattern, "pkcs11.txt"))
		if err != nil {
			return st, err
		}
		for _, f := range files {
			text, err := os.ReadFile(f)
			if err != nil {
				return st, err
			}
			st.Browsers = append(st.Browsers, Browser{Name: c.name, Enabled: hasModule(string(text), b.modulePath()), config: f})
		}
	}
	return st, nil
}

// set uključuje ili isključuje modul u svim pronađenim browserima.
func (b *browserSetup) set(enable bool) error {
	st, err := b.status()
	if err != nil {
		return err
	}
	if !st.Supported {
		return errors.New("podešavanje browsera na ovom sistemu još nije podržano")
	}
	if len(st.Browsers) == 0 {
		return errors.New("nijedan browser nije pronađen; otvorite ga jednom, pa pokušajte ponovo")
	}
	if enable {
		if err := os.MkdirAll(filepath.Dir(b.modulePath()), 0o755); err != nil {
			return err
		}
		if err := replaceFile(b.modulePath(), b.module, 0o644); err != nil {
			return err
		}
	}
	for _, br := range st.Browsers {
		old, err := os.ReadFile(br.config)
		if err != nil {
			return err
		}
		if enable {
			importMUPCerts(filepath.Dir(br.config))
		}
		updated := withoutModule(string(old))
		if enable {
			updated += b.moduleBlock()
		}
		if updated == string(old) {
			continue
		}
		// Prva kopija ostaje kao original.
		backup := br.config + ".racunbox-backup"
		if _, err := os.Stat(backup); errors.Is(err, os.ErrNotExist) {
			if err := os.WriteFile(backup, old, 0o600); err != nil {
				return err
			}
		}
		if err := replaceFile(br.config, []byte(updated), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// importMUPCerts dodaje MUP sertifikate bez ikakvog poverenja (",,"), samo da
// browser poveže sertifikat sa kartice sa izdavaocem. Greška nije presudna.
func importMUPCerts(dir string) {
	certutil, err := exec.LookPath("certutil")
	if err != nil {
		return
	}
	if _, err := os.Stat(filepath.Join(dir, "cert9.db")); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for name, der := range map[string][]byte{"MUP Root CA 4": mupRootCA, "MUP Gradjani CA 4": mupCitizensCA} {
		cmd := exec.CommandContext(ctx, certutil, "-A", "-d", "sql:"+dir, "-n", name, "-t", ",,")
		cmd.Stdin = strings.NewReader(string(der))
		if out, err := cmd.CombinedOutput(); err != nil {
			log.Printf("dodavanje sertifikata %s: %v: %s", name, err, out)
		}
	}
}

// moduleBlock je upis našeg modula u pkcs11.txt.
func (b *browserSetup) moduleBlock() string {
	return fmt.Sprintf("library=%s\nname=%s\nNSS=trustOrder=100\n\n", b.modulePath(), moduleName)
}

func hasModule(text, path string) bool {
	for _, block := range strings.Split(text, "\n\n") {
		if isOurBlock(block) && strings.Contains("\n"+block+"\n", "\nlibrary="+path+"\n") {
			_, err := os.Stat(path)
			return err == nil
		}
	}
	return false
}

func isOurBlock(block string) bool {
	return strings.Contains("\n"+block+"\n", "\nname="+moduleName+"\n")
}

// withoutModule uklanja samo naš blok, a ostale prepisuje bez izmena.
func withoutModule(text string) string {
	var out strings.Builder
	for _, block := range strings.Split(text, "\n\n") {
		if strings.TrimSpace(block) == "" || isOurBlock(block) {
			continue
		}
		out.WriteString(strings.Trim(block, "\n") + "\n\n")
	}
	return out.String()
}

// replaceFile menja fajl odjednom, pa prekid ne može da ostavi pola fajla.
func replaceFile(path string, data []byte, mode os.FileMode) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".racunbox-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Chmod(mode), tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
