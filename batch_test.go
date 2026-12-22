package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/digitorus/timestamp"
)

// testTSA je lokalni server za vremenski žig sa sertifikatom koji niko ne poznaje.
func testTSA(t *testing.T, user, password string) string {
	t.Helper()
	key, _ := testSigner(t)
	usage, _ := asn1.Marshal([]asn1.ObjectIdentifier{{1, 3, 6, 1, 5, 5, 7, 3, 8}})
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{Organization: []string{"Probni žig"}},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 37}, Critical: true, Value: usage}}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != user || p != password {
			http.Error(w, "prijava", http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		req, err := timestamp.ParseRequest(body)
		if err != nil {
			t.Error(err)
			return
		}
		ts := timestamp.Timestamp{HashAlgorithm: req.HashAlgorithm, HashedMessage: req.HashedMessage, Time: time.Now(),
			Policy: asn1.ObjectIdentifier{1, 2, 3}, Nonce: req.Nonce, AddTSACertificate: true}
		resp, err := ts.CreateResponseWithOpts(cert, key, crypto.SHA256)
		if err != nil {
			t.Error(err)
		}
		w.Write(resp)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestTimestamp(t *testing.T) {
	key, cert := testSigner(t)
	out, _, err := signOne(demoPDF(t), key, cert, Stamp{}, TSA{URL: testTSA(t, "ana", "tajna"), User: "ana", Password: "tajna"})
	if err != nil {
		t.Fatal(err)
	}
	views, err := checkPDF(out)
	if err != nil || len(views) != 1 {
		t.Fatal(views, err)
	}
	if v := views[0]; !strings.HasSuffix(v.Time, "vremenski žig (Probni žig)") || v.trustedTime || v.Status != "warn" || !strings.Contains(strings.Join(v.Notes, " "), "žiga nije prepoznat") {
		t.Errorf("nepoznat izdavalac mora da bude prijavljen: %+v", v)
	}

	// Bez žiga koji je tražen dokument ne sme da nastane.
	for _, tsa := range []TSA{{URL: testTSA(t, "ana", "tajna")}, {URL: "http://127.0.0.1:1"}} {
		if out, stop, err := signOne(demoPDF(t), key, cert, Stamp{}, tsa); err == nil || !stop || out != nil {
			t.Errorf("%s: %v %v", tsa.URL, stop, err)
		}
	}
	// Pravi server, samo na zahtev, jer traži internet.
	if os.Getenv("INTERNET") != "" {
		out, _, err := signOne(demoPDF(t), key, cert, Stamp{Visible: true}, TSA{URL: defaultTSA})
		if err != nil {
			t.Fatal(err)
		}
		views, _ := checkPDF(out)
		t.Logf("%+v", views[0])
		if !views[0].trustedTime {
			t.Error("DigiCert mora da bude prepoznat")
		}
		if dir := os.Getenv("OUT"); dir != "" {
			os.WriteFile(filepath.Join(dir, "zig.pdf"), out, 0o644)
		}
	}
}

func TestTSAValidate(t *testing.T) {
	for _, ok := range []TSA{{}, {URL: defaultTSA}, {URL: "https://tsa.example/x", User: "a", Password: "b"}} {
		if err := ok.validate(); err != nil {
			t.Errorf("%+v: %v", ok, err)
		}
	}
	for _, bad := range []TSA{{URL: "tsa.example"}, {URL: "ftp://tsa.example"}, {URL: "https://a:b@tsa.example"},
		{URL: "http://tsa.example", User: "a", Password: "b"}, {URL: "https://tsa.example", User: "a"}} {
		if bad.validate() == nil {
			t.Errorf("mora da bude odbijeno: %+v", bad)
		}
	}
}

// brokenSigner prestaje da radi posle zadatog broja potpisa, kao izvađena kartica.
type brokenSigner struct {
	*rsa.PrivateKey
	left int
}

func (s *brokenSigner) Sign(r io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	if s.left--; s.left < 0 {
		return nil, errors.New("kartica je izvađena")
	}
	return s.PrivateKey.Sign(r, digest, opts)
}

func TestSignAll(t *testing.T) {
	key, cert := testSigner(t)
	good := demoPDF(t)
	docs := []*openedPDF{{"a.pdf", good}, {"los.pdf", []byte("%PDF-nije")}, {"a.pdf", good}}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a_potpisano.pdf"), []byte("staro"), 0o600)

	var steps []int
	sum := signAll(docs, make([]Stamp, 3), TSA{}, key, cert, dir, func(n int) { steps = append(steps, n) })
	if sum.Done != 2 || sum.Path != dir || len(sum.Failed) != 1 || sum.Failed[0].Name != "los.pdf" || len(steps) != 3 {
		t.Errorf("%+v %v", sum, steps)
	}
	if old, _ := os.ReadFile(filepath.Join(dir, "a_potpisano.pdf")); string(old) != "staro" {
		t.Error("postojeći fajl je prepisan")
	}
	for _, name := range []string{"a_potpisano (2).pdf", "a_potpisano (3).pdf"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.HasPrefix(data, good) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if views, err := checkPDF(data); err != nil || len(views) != 1 || views[0].Status == "bad" {
			t.Errorf("%s: %+v %v", name, views, err)
		}
	}

	// Kad kartica otkaže, ostali dokumenti se ni ne pokušavaju.
	docs = []*openedPDF{{"1.pdf", good}, {"2.pdf", good}, {"3.pdf", good}}
	card := &brokenSigner{key, 1}
	sum = signAll(docs, make([]Stamp, 3), TSA{}, card, cert, t.TempDir(), func(int) {})
	if sum.Done != 1 || len(sum.Failed) != 2 || card.left != -1 {
		t.Errorf("%+v, pokušaja %d", sum, card.left)
	}
}

func TestOpenAndRemove(t *testing.T) {
	dir, s := t.TempDir(), &TokenService{}
	var paths []string
	for _, name := range []string{"1.pdf", "2.pdf", "3.txt"} {
		data := []byte("%PDF-1.7 " + name)
		if name == "3.txt" {
			data = []byte("tekst")
		}
		paths = append(paths, filepath.Join(dir, name))
		os.WriteFile(paths[len(paths)-1], data, 0o600)
	}
	if list, err := s.open(paths[:2]); err != nil || strings.Join(list, ",") != "1.pdf,2.pdf" {
		t.Fatal(list, err)
	}
	if _, err := s.open(paths); err == nil || len(s.current()) != 2 {
		t.Error("loš fajl mora da ostavi prethodni izbor")
	}
	if list := s.RemovePDF(0); strings.Join(list, ",") != "2.pdf" || s.document(1) != nil {
		t.Error("izbacivanje:", list)
	}
}

func TestTimestampSettings(t *testing.T) {
	s := &SettingsService{path: filepath.Join(t.TempDir(), "x", "settings.json")}
	if err := errors.Join(s.SetTimestamp(true, "https://tsa.example", "ana"), s.SetTheme("dark")); err != nil {
		t.Fatal(err)
	}
	if v := s.Timestamp(); !v.On || v.URL != "https://tsa.example" || v.User != "ana" || s.theme() != "dark" {
		t.Errorf("podešavanja nisu sačuvana zajedno: %+v %s", v, s.theme())
	}
}
