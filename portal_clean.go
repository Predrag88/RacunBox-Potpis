//go:build linux || darwin || windows

package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// startClean pokreće browser sa praznim, privremenim profilom i briše profil
// kad se browser zatvori. Komandu pravi command.
func startClean(root string, command func(profile string) (*exec.Cmd, error)) bool {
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
	cmd, err := command(profile)
	if err == nil {
		detach(cmd)
		err = cmd.Start()
	}
	if err != nil {
		log.Print("pokretanje browsera: ", err)
		os.RemoveAll(profile)
		return false
	}
	go func() {
		cmd.Wait()
		// Sesija ne ostaje na disku. Pomoćni procesi browsera upisuju još neko
		// vreme posle gašenja, na sporom računaru i duže, pa se brisanje ponavlja.
		for range 40 {
			os.RemoveAll(profile)
			time.Sleep(500 * time.Millisecond)
		}
	}()
	return true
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

// justCreated važi za profil čiji browser se tek pokreće. macOS pri prvom
// otvaranju proverava ceo Firefox, a to može da traje nekoliko minuta.
func justCreated(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && time.Since(info.ModTime()) < 10*time.Minute
}
