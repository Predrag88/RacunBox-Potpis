//go:build (linux || darwin || windows) && cgo

package main

import (
	"context"
	"crypto"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/moov-io/signedxml"

	"racunbox.rs/karta/internal/pkcs11"
)

// Ovi testovi traže SoftHSM (softversku karticu); vidi test/token.sh.
func softToken(t *testing.T) string {
	module := os.Getenv("SOFTHSM_MODULE")
	if module == "" {
		t.Skip("SOFTHSM_MODULE nije podešen")
	}
	return module
}

func TestSignPDFWithToken(t *testing.T) {
	module := softToken(t)
	input, _, err := demoDocument().BuildPdf()
	if err != nil {
		t.Fatal(err)
	}
	called := false
	for _, pin := range []string{"99", "9999"} {
		if err := withCardSigner(module, pin, func(crypto.Signer, *x509.Certificate) error { called = true; return nil }); err == nil || called {
			t.Fatalf("PIN %s mora da bude odbijen: %v", pin, err)
		}
	}
	out := os.Getenv("OUT")
	signed := input
	for name, stamp := range testStamps { // više potpisa na istom dokumentu
		err := withCardSigner(module, "1234", func(s crypto.Signer, c *x509.Certificate) error {
			if c.Subject.CommonName != "Đorđe Čolić 0101990710020-SIGN" {
				t.Errorf("izabran pogrešan sertifikat: %s", c.Subject.CommonName)
			}
			var err error
			signed, err = signPDF(signed, s, c, stamp, TSA{}, time.Now())
			return err
		})
		if err != nil {
			t.Fatal(name, err)
		}
		if out != "" {
			os.WriteFile(filepath.Join(out, "signed-"+name+".pdf"), signed, 0o644)
		}
	}
	// Više dokumenata uz jednu prijavu.
	docs := []*openedPDF{{"1.pdf", input}, {"2.pdf", input}, {"3.pdf", input}}
	if err := withCardSigner(module, "1234", func(s crypto.Signer, c *x509.Certificate) error {
		if sum := signAll(docs, make([]Stamp, 3), TSA{}, s, c, t.TempDir(), func(int) {}); sum.Done != 3 {
			t.Errorf("više dokumenata: %+v", sum)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(signed), string(input)) {
		t.Error("originalni sadržaj je izmenjen")
	}
}

func TestEporeziWithToken(t *testing.T) {
	server, err := startSmartBox(softToken(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	dial := func(origin string) (*websocket.Conn, error) {
		c, _, err := websocket.Dial(ctx, "ws://127.0.0.1:17165", &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}})
		return c, err
	}
	if _, err := dial("https://zlonamerni.example"); err == nil {
		t.Fatal("strani sajt ne sme da priđe kartici")
	}
	c, err := dial("https://eporezi.purs.gov.rs")
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	c.SetReadLimit(1 << 20)
	read := func() (m struct {
		Operation string
		Payload   map[string]any
	}) {
		_, data, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	ask := func(op string, input map[string]any) map[string]any {
		msg, _ := json.Marshal(map[string]any{"operation": op, "input": input})
		if err := c.Write(ctx, websocket.MessageText, msg); err != nil {
			t.Fatal(err)
		}
		m := read()
		if m.Operation != op {
			t.Fatalf("%s: odgovor %+v", op, m)
		}
		return m.Payload
	}

	if m := read(); m.Operation != "ON_OPEN_EVENT" {
		t.Fatalf("pozdrav: %+v", m)
	}
	ask("GET_INFO", map[string]any{"sbSession": "test"})
	ask("GET_PROVIDERS", nil)
	terminals := ask("GET_TERMINALS", map[string]any{"providerId": int(pkcs11.CardVendorMup)})["terminals"].([]any)
	var id int
	fmt.Sscan(terminals[0].(map[string]any)["id"].(string), &id)
	certs := ask("GET_CERTIFICATES", map[string]any{"terminalId": id, "pin": "1234"})["certificates"].([]any)
	if len(certs) != 1 {
		t.Fatalf("očekivan samo sertifikat za potpis: %v", certs)
	}
	xml := base64.StdEncoding.EncodeToString([]byte("<login><korisnik>Čolić</korisnik></login>"))
	reply := ask("GET_SIGNED_XML", map[string]any{"certificate": certs[0], "pin": "1234", "xml": xml})
	signed, err := base64.StdEncoding.DecodeString(reply["xml"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("OUT"); out != "" {
		os.WriteFile(filepath.Join(out, "eporezi.xml"), signed, 0o644)
	}
	v, err := signedxml.NewValidator(string(signed))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.ValidateReferences(); err != nil {
		t.Errorf("XML potpis: %v", err)
	}

	server.Close()
	if _, err := dial("https://eporezi.purs.gov.rs"); err == nil {
		t.Error("posle isključivanja server mora da prestane da radi")
	}
	closeTokens()
}

func TestSignerNameHidesJMBG(t *testing.T) {
	c := &x509.Certificate{}
	c.Subject.CommonName = "Petar Petrović 0101990710020-0101990710020"
	if got := signerName(c); got != "Petar Petrović" {
		t.Errorf("ime: %q", got)
	}
}
