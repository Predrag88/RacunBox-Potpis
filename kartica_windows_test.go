package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestForLogin(t *testing.T) {
	mup, err := x509.ParseCertificate(mupGradjani)
	if err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, c := range []struct {
		name   string
		issuer *x509.Certificate
		usage  x509.KeyUsage
		until  time.Time
		want   bool
	}{
		{"Auth", mup, x509.KeyUsageDigitalSignature, now.Add(time.Hour), true},
		{"Sign", mup, x509.KeyUsageContentCommitment, now.Add(time.Hour), false},
		{"istekao", mup, x509.KeyUsageDigitalSignature, now.Add(-time.Hour), false},
		{"drugi izdavalac", &x509.Certificate{Subject: pkix.Name{CommonName: "Drugi"}}, x509.KeyUsageDigitalSignature, now.Add(time.Hour), false},
	} {
		tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: c.name}, NotBefore: now.Add(-2 * time.Hour), NotAfter: c.until, KeyUsage: c.usage}
		issuer := &x509.Certificate{RawSubject: c.issuer.RawSubject, Subject: c.issuer.Subject}
		der, err := x509.CreateCertificate(rand.Reader, tpl, issuer, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		if got := forLogin(der, now); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	if forLogin([]byte("nije sertifikat"), now) {
		t.Error("prihvaćen neispravan sertifikat")
	}
}

func TestAddIssuers(t *testing.T) {
	for range 2 { // ponovljeno dodavanje ne sme da pravi duplikate
		if err := addIssuers(); err != nil {
			t.Fatal(err)
		}
	}
	store, err := openStore("CA")
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CertCloseStore(store, 0)
	hash := 0
	var ctx *windows.CertContext
	for {
		if ctx, _ = windows.CertEnumCertificatesInStore(store, ctx); ctx == nil {
			break
		}
		if ctx.Length == uint32(len(mupGradjani)) || ctx.Length == uint32(len(mupRoot)) {
			hash++
		}
	}
	if hash != 2 {
		t.Errorf("sertifikata MUP-a: %d", hash)
	}
	t.Log("kartica u Windows-u:", cardInWindows(), "drajver:", driverInstalled())
}

func TestProfileInUseChrome(t *testing.T) {
	dir := t.TempDir()
	path, _ := windows.UTF16PtrFromString(filepath.Join(dir, "lockfile"))
	h, err := windows.CreateFile(path, windows.GENERIC_WRITE, 0, nil, windows.CREATE_ALWAYS, windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !profileInUse(dir) {
		t.Error("otvoren profil je proglašen slobodnim")
	}
	windows.CloseHandle(h)
	os.WriteFile(filepath.Join(dir, "lockfile"), nil, 0o600)
	if profileInUse(dir) {
		t.Error("zatvoren profil je proglašen zauzetim")
	}
}
