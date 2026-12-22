package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestP11kitConfig(t *testing.T) {
	dir := t.TempDir()
	system, user := filepath.Join(dir, "system"), filepath.Join(dir, "pkcs11", "modules", "opensc.module")

	if err := writeP11kitConfig(system, user); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(user); err == nil {
		t.Fatal("bez OpenSC-a fajl ne treba da postoji")
	}

	os.WriteFile(system, nil, 0o644)
	if err := writeP11kitConfig(system, user); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(user); string(data) != p11kitConfig {
		t.Errorf("sadržaj: %q", data)
	}

	os.WriteFile(user, []byte("tuđe"), 0o644)
	if err := writeP11kitConfig(system, user); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(user); string(data) != "tuđe" {
		t.Error("postojeće podešavanje je prepisano")
	}
}
