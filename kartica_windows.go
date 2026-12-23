package main

import (
	"bytes"
	"crypto/x509"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Sertifikati izdavaoca lične karte (MUP), javni.
//
//go:embed module/mup-root.der
var mupRoot []byte

//go:embed module/mup-gradjani.der
var mupGradjani []byte

const certKeyProvInfo = 2 // CERT_KEY_PROV_INFO_PROP_ID

var certGetProperty = windows.NewLazySystemDLL("crypt32.dll").NewProc("CertGetCertificateContextProperty")

func openStore(name string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	return windows.CertOpenStore(windows.CERT_STORE_PROV_SYSTEM, 0, 0, windows.CERT_SYSTEM_STORE_CURRENT_USER, uintptr(unsafe.Pointer(p)))
}

// addIssuers dodaje MUP sertifikate među posredne izdavaoce korisnika, bez
// ikakvog poverenja, samo da browser poveže sertifikat sa kartice sa izdavaocem.
func addIssuers() error {
	store, err := openStore("CA")
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(store, 0)
	for _, der := range [][]byte{mupRoot, mupGradjani} {
		cert, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING, &der[0], uint32(len(der)))
		if err != nil {
			return fmt.Errorf("sertifikat MUP-a: %w", err)
		}
		err = windows.CertAddCertificateContextToStore(store, cert, windows.CERT_STORE_ADD_REPLACE_EXISTING, nil)
		windows.CertFreeCertificateContext(cert)
		if err != nil {
			return fmt.Errorf("sertifikat MUP-a: %w", err)
		}
	}
	return nil
}

// cardInWindows kaže da li Windows ima sertifikat za prijavu sa lične karte,
// preko našeg ili nekog drugog drajvera.
func cardInWindows() bool {
	store, err := openStore("MY")
	if err != nil {
		return false
	}
	defer windows.CertCloseStore(store, 0)
	var ctx *windows.CertContext
	for {
		if ctx, err = windows.CertEnumCertificatesInStore(store, ctx); err != nil || ctx == nil {
			return false
		}
		if !forLogin(unsafe.Slice(ctx.EncodedCert, ctx.Length), time.Now()) {
			continue
		}
		var size uint32
		if ok, _, _ := certGetProperty.Call(uintptr(unsafe.Pointer(ctx)), certKeyProvInfo, 0, uintptr(unsafe.Pointer(&size))); ok != 0 {
			windows.CertFreeCertificateContext(ctx)
			return true
		}
	}
}

// forLogin prepoznaje važeći sertifikat „Auth“ koji je izdao MUP.
func forLogin(der []byte, now time.Time) bool {
	issuer, err := x509.ParseCertificate(mupGradjani)
	if err != nil {
		return false
	}
	cert, err := x509.ParseCertificate(der)
	return err == nil && bytes.Equal(cert.RawIssuer, issuer.RawSubject) && now.Before(cert.NotAfter) &&
		cert.KeyUsage&x509.KeyUsageDigitalSignature != 0
}

func driverInstalled() bool {
	const cards = `SOFTWARE\Microsoft\Cryptography\Calais\SmartCards`
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, cards, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return false
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	for _, name := range names {
		if !strings.HasPrefix(name, "RacunBox licna karta ") {
			continue
		}
		card, err := registry.OpenKey(registry.LOCAL_MACHINE, cards+`\`+name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		path, _, err := card.GetStringValue("80000001")
		card.Close()
		if err == nil && isFile(path) {
			return true
		}
	}
	return false
}

// installDriver pokreće drajver.nsi pod imenom iz setup.nsi, za koji Windows traži dozvolu administratora.
func installDriver() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	path := filepath.Join(filepath.Dir(exe), "Drajver za ličnu kartu.exe")
	if !isFile(path) {
		return errors.New("nema fajla " + path)
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// Vraća grešku ako korisnik ne da dozvolu.
	if err := windows.ShellExecute(0, verb, file, nil, nil, windows.SW_HIDE); err != nil {
		return err
	}
	for range 120 {
		if driverInstalled() {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("drajver nije upisan")
}
