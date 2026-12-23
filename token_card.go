//go:build (linux || darwin || windows) && cgo

package main

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	p11 "github.com/miekg/pkcs11"
	"github.com/ubavic/bas-celik/v2/card"

	"racunbox.rs/karta/internal/pkcs11"
	"racunbox.rs/karta/internal/smartbox"
)

// installModule kopira ugrađeni PKCS#11 modul u folder korisnika.
func installModule() (string, error) {
	b, err := newBrowserSetup()
	if err != nil {
		return "", err
	}
	path := b.modulePath()
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b.module) {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return path, replaceFile(path, b.module, 0o644)
}

// startSmartBox pokreće lokalnu zamenu za SmartBox, dostupnu samo na 127.0.0.1
// i samo stranicama ePoreza.
func startSmartBox(module string) (io.Closer, error) {
	_, _, server, err := smartbox.StartServer([]pkcs11.ModulePath{{Vendor: pkcs11.CardVendorMup, Path: module}})
	switch {
	case err == nil:
		return server, nil
	case strings.Contains(err.Error(), "no valid pkcs11"): // modul se ne učitava kad pcscd ne radi
		if runtime.GOOS == "darwin" {
			return nil, fmt.Errorf("Modul za karticu nije učitan. Ponovo pokrenite računar, pa pokušajte ponovo. (%w)", err)
		}
		return nil, errors.New("Servis za kartice ne radi. Pokrenite ga u terminalu: sudo systemctl enable --now pcscd.socket")
	default:
		return nil, fmt.Errorf("Zatvorite SmartBox ako je pokrenut, pa pokušajte ponovo. (%w)", err)
	}
}

func closeTokens() { pkcs11.Deinit() }

// cardSigner potpisuje ključem sa kartice.
type cardSigner struct {
	session *pkcs11.PkcsModuleSession
	cert    pkcs11.NamedCert
	relogin func() error // nil dok kartica ne potpiše bar jednom
	login   func() error
}

func (s *cardSigner) Public() crypto.PublicKey { return s.cert.Certificate.PublicKey }

func (s *cardSigner) Sign(_ io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	if opts.HashFunc() != crypto.SHA256 {
		return nil, errors.New("podržan je samo SHA-256")
	}
	sig, err := s.session.SignDigest(s.cert.Id, digest)
	// Neke kartice traže prijavu pre svakog potpisa. PIN se ponavlja samo ako
	// je ovom prijavom već nešto potpisano, dakle kad je sigurno tačan.
	var code p11.Error
	if errors.As(err, &code) && code == p11.CKR_USER_NOT_LOGGED_IN && s.relogin != nil {
		relogin := s.relogin
		s.relogin = nil
		if err := relogin(); err != nil {
			return nil, err
		}
		sig, err = s.session.SignDigest(s.cert.Id, digest)
	}
	if err != nil {
		return nil, err
	}
	// Neispravan potpis ne sme da završi u dokumentu.
	pub, ok := s.Public().(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("sertifikat nema RSA ključ")
	}
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest, sig); err != nil {
		return nil, errors.New("kartica je vratila neispravan potpis")
	}
	s.relogin = s.login
	return sig, nil
}

func cardSlots(module string) (*pkcs11.PkcsModuleSession, []uint, error) {
	if loaded, err := pkcs11.LoadModules([]pkcs11.ModulePath{{Vendor: pkcs11.CardVendorMup, Path: module}}); len(loaded) == 0 {
		return nil, nil, fmt.Errorf("modul za karticu nije učitan: %w", err)
	}
	session, err := pkcs11.GetPkcsSession(pkcs11.CardVendorMup)
	if err != nil {
		return nil, nil, err
	}
	slots, _, err := session.ListSlots()
	return session, slots, err
}

// withCardSigner se prijavljuje PIN-om jednom i daje potpisnika sa sertifikatom
// za potpisivanje. Pogrešan PIN se nikad ne šalje dva puta.
func withCardSigner(module, pin string, use func(crypto.Signer, *x509.Certificate) error) error {
	if !card.ValidatePin(pin) {
		return errors.New("PIN mora da ima od 4 do 8 cifara. Kartici ništa nije poslato.")
	}
	session, slots, err := cardSlots(module)
	if err != nil || len(slots) == 0 {
		// Windows gasi servis za kartice kad se čitač isključi, a ranije učitan
		// modul tada ne vidi nov čitač. PIN još nije poslat.
		pkcs11.Deinit()
		session, slots, err = cardSlots(module)
	}
	if err != nil {
		return err
	}
	if len(slots) == 0 {
		return errors.New("U čitaču nema lične karte sa sertifikatom. Ako je kartica ubačena, sertifikat još nije upisan. Upisuje se u policijskoj upravi.")
	}

	err = session.OpenSessionAndLogin(pin, int(slots[0]))
	switch {
	case errors.Is(err, pkcs11.ErrPinIncorrect):
		return errors.New("Pogrešan PIN. Nemojte da pogađate: posle 3 pogrešna pokušaja kartica se blokira. PIN je u koverti koju ste dobili uz karticu.")
	case errors.Is(err, pkcs11.ErrPinLocked):
		return errors.New("PIN je blokiran. Podnesite lično zahtev za deblokadu u policijskoj stanici. Tada možete da izaberete i nov PIN.")
	case err != nil:
		return err
	}
	defer session.CloseSession()

	certs, err := session.GetCertificates()
	if err != nil {
		return err
	}
	certs = pkcs11.FilterValidCertificates(certs, pkcs11.CardVendorMup, time.Now())
	if len(certs) == 0 {
		return errors.New("Na kartici nema važećeg sertifikata za potpisivanje. Upisuje se ili obnavlja u policijskoj upravi.")
	}
	login := func() error { return session.OpenSessionAndLogin(pin, int(slots[0])) }
	return use(&cardSigner{session: session, cert: certs[0], login: login}, certs[0].Certificate)
}
