package main

import (
	"crypto/x509"
	_ "embed"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/digitorus/timestamp"
)

// defaultTSA je besplatan i ne traži nalog. Nije kvalifikovan po srpskom zakonu.
const defaultTSA = "http://timestamp.digicert.com"

const tsaTimeout = 20 * time.Second

// Koren za defaultTSA, za sisteme koji ga nemaju.
//
//go:embed assets/DigiCertTrustedRootG4.der
var digicertRoot []byte

// TSA je server za vremenski žig. Prazan URL znači potpis bez žiga. Server
// dobija samo otisak potpisa, a ne dokument.
type TSA struct {
	URL      string `json:"url"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"` // nigde se ne čuva
}

func (t TSA) validate() error {
	if t.URL == "" {
		return nil
	}
	u, err := url.Parse(t.URL)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("Adresa servera za vremenski žig nije ispravna. Treba da počinje sa https://")
	}
	if u.User != nil {
		return errors.New("Korisničko ime i lozinku za vremenski žig unesite u posebna polja, a ne u adresu.")
	}
	if (t.User == "") != (t.Password == "") {
		return errors.New("Za vremenski žig unesite i korisničko ime i lozinku, ili ostavite oba polja prazna.")
	}
	if t.Password != "" && u.Scheme != "https" {
		return errors.New("Lozinka za vremenski žig sme da se šalje samo na adresu koja počinje sa https://")
	}
	return nil
}

// tsaName vraća ime izdavaoca žiga i da li ga sistem prepoznaje.
func tsaName(ts *timestamp.Timestamp) (name string, trusted bool) {
	if len(ts.Certificates) == 0 {
		return "", false
	}
	cert := ts.Certificates[0]
	name = strings.Join(cert.Subject.Organization, ", ")
	if name == "" {
		name = cert.Subject.CommonName
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		roots = x509.NewCertPool()
	}
	if root, err := x509.ParseCertificate(digicertRoot); err == nil {
		roots.AddCert(root)
	}
	between := x509.NewCertPool()
	for _, c := range ts.Certificates[1:] {
		between.AddCert(c)
	}
	_, err = cert.Verify(x509.VerifyOptions{Roots: roots, Intermediates: between, CurrentTime: ts.Time, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping}})
	return name, err == nil
}
