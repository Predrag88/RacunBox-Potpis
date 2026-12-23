package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"fmt"
	"image/jpeg"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ebfe/scard"
	"github.com/ubavic/bas-celik/v2/card"
	"github.com/ubavic/bas-celik/v2/document"
)

func TestMain(m *testing.M) {
	document.Configure(document.DocumentConfig{FontRegular: fontRegular, FontBold: fontBold, RfzoLogo: rfzoLogo})
	os.Exit(m.Run())
}

// fakeCard odgovara na APDU komande kao prava kartica.
type fakeCard struct {
	t        *testing.T
	atr      []byte
	files    map[[2]byte][]byte
	selected []byte

	pin      string // prazno: VERIFY nije dozvoljen
	tries    int
	verifies int
}

func (c *fakeCard) Status() (*scard.CardStatus, error)     { return &scard.CardStatus{Atr: c.atr}, nil }
func (c *fakeCard) BeginTransaction() error                { return nil }
func (c *fakeCard) EndTransaction(scard.Disposition) error { return nil }

func (c *fakeCard) Transmit(cmd []byte) ([]byte, error) {
	ok, notFound := []byte{0x90, 0x00}, []byte{0x6A, 0x82}
	switch cmd[1] {
	case 0xA4:
		name := cmd[5 : 5+int(cmd[4])]
		if cmd[2] == 0x04 { // izbor aplikacije: samo SERID
			if bytes.Equal(name, []byte{0xF3, 0x81, 0, 0, 2, 'S', 'E', 'R', 'I', 'D', 1}) {
				return ok, nil
			}
			if c.pin != "" && bytes.HasSuffix(name, []byte("PKCS-15")) {
				return ok, nil
			}
			return notFound, nil
		}
		f, found := c.files[[2]byte{name[0], name[1]}]
		if !found {
			return notFound, nil
		}
		c.selected = f
		return ok, nil
	case 0xB0:
		off := min(int(cmd[2])<<8|int(cmd[3]), len(c.selected))
		end := min(off+int(cmd[4]), len(c.selected))
		return append(bytes.Clone(c.selected[off:end]), ok...), nil
	case 0x20:
		if c.pin == "" {
			break
		}
		c.verifies++
		if !bytes.Equal(cmd[5:], card.PadPin(c.pin)) {
			c.tries--
			return []byte{0x63, 0xC0 | byte(c.tries)}, nil
		}
		return ok, nil
	case 0x24:
		if c.pin == "" || !bytes.Equal(cmd[5:13], card.PadPin(c.pin)) {
			break
		}
		c.pin = string(bytes.TrimRight(cmd[13:21], "\x00"))
		return ok, nil
	}
	c.t.Errorf("neočekivana komanda kartici: % X", cmd) // npr. VERIFY bi trošio PIN
	return []byte{0x6D, 0x00}, nil
}

func file(body []byte) []byte {
	h := make([]byte, 4)
	binary.LittleEndian.PutUint16(h[2:], uint16(len(body)))
	return append(h, body...)
}

func tlvs(kv map[uint16]string) []byte {
	var out []byte
	for tag, v := range kv {
		out = binary.LittleEndian.AppendUint16(out, tag)
		out = binary.LittleEndian.AppendUint16(out, uint16(len(v)))
		out = append(out, v...)
	}
	return out
}

func newFakeID(t *testing.T) *fakeCard {
	var photo bytes.Buffer
	if err := jpeg.Encode(&photo, demoPortrait(), nil); err != nil {
		t.Fatal(err)
	}
	return &fakeCard{t: t, atr: card.GEMALTO_ATR_4, files: map[[2]byte][]byte{
		{0x0F, 0x02}: file(tlvs(map[uint16]string{1546: "123456789", 1547: "ID", 1549: "01012020", 1550: "01012030"})),
		{0x0F, 0x03}: file(tlvs(map[uint16]string{1558: "0000000000000", 1559: "Петровић", 1560: "Петар", 1566: "02031990"})),
		{0x0F, 0x04}: file(tlvs(map[uint16]string{1569: "Vračar", 1570: "Beograd", 1571: "Test", 1572: "12"})),
		{0x0F, 0x06}: file(append([]byte{0, 0, 0, 0}, photo.Bytes()...)),
	}}
}

func TestReadIDCard(t *testing.T) {
	got, err := readDocument(newFakeID(t))
	if err != nil {
		t.Fatal(err)
	}
	doc := got.(*document.IdDocument)
	if doc.Surname != "Петровић" || doc.DocRegNo != "123456789" || doc.DateOfBirth != "02.03.1990." {
		t.Errorf("pogrešni podaci: %+v", doc)
	}
	if doc.Portrait == nil || doc.Portrait.Bounds().Dx() != 240 {
		t.Error("fotografija nije pročitana cela")
	}
	pdf, _, err := doc.BuildPdf()
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("PDF: %v", err)
	}
	if out := os.Getenv("PDF_OUT"); out != "" {
		os.WriteFile(out, pdf, 0o600)
	}
}

func TestBadCards(t *testing.T) {
	unknown := newFakeID(t)
	unknown.atr = []byte{1, 2, 3}
	if _, err := readDocument(unknown); !errors.Is(err, errUnsupported) {
		t.Errorf("nepoznata kartica: %v", err)
	}

	broken := newFakeID(t)
	broken.files[[2]byte{0x0F, 0x03}] = file([]byte{1, 2, 0xFF, 0xFF, 0})
	if _, err := readDocument(broken); err == nil {
		t.Error("oštećen fajl mora da vrati grešku")
	}
}

func TestExpiry(t *testing.T) {
	d := &document.IdDocument{ExpiryDate: "01.01.2030."}
	at := func(day, hour int) bool {
		return newCardView(d, time.Date(2030, 1, day, hour, 0, 0, 0, time.Local)).Expired
	}
	if at(1, 23) || !at(2, 0) {
		t.Error("karta važi zaključno sa datumom isteka")
	}
	if newCardView(&document.IdDocument{}, time.Now()).Expired {
		t.Error("karta bez datuma nije istekla")
	}
}

func TestStateClearsDocument(t *testing.T) {
	s := NewCardService(false)
	s.setState(State{Kind: KindReady}, demoDocument())
	s.setState(State{Kind: KindNoCard}, nil)
	if _, err := s.SavePDF(false); err == nil {
		t.Error("posle vađenja kartice podaci moraju da nestanu")
	}
}

func TestFiles(t *testing.T) {
	if got := fileBase(&document.IdDocument{GivenName: "Ana Marija", Surname: "../Ilić"}); got != "Ana_Marija_..Ilić" {
		t.Errorf("ime fajla: %q", got)
	}
	p := filepath.Join(t.TempDir(), "a.pdf")
	if err := writePrivate(p, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("dozvole: %v", fi.Mode())
	}
}

func TestChangePIN(t *testing.T) {
	c := newFakeID(t)
	c.pin, c.tries = "1234", 3

	for _, bad := range [][2]string{{"12", "5678"}, {"1234", "56a8"}, {"1234", "1234"}, {"1234", "123456789"}} {
		if r := changePIN(c, bad[0], bad[1]); r.OK || c.verifies != 0 {
			t.Fatalf("%v: neispravan unos ne sme da stigne do kartice: %+v", bad, r)
		}
	}
	if r := changePIN(c, "9999", "5678"); r.OK || r.TriesLeft != 2 || c.verifies != 1 {
		t.Fatalf("pogrešan PIN se šalje tačno jednom: %+v, poslato %d", r, c.verifies)
	}
	if r := changePIN(c, "1234", "567890"); !r.OK || c.pin != "567890" {
		t.Fatalf("promena: %+v, pin %q", r, c.pin)
	}
	c.tries = 1
	if r := changePIN(c, "0000", "1111"); r.OK || r.TriesLeft != 0 || !strings.Contains(r.Message, "blokiran") {
		t.Fatalf("blokada: %+v", r)
	}
}

func TestOtherDocuments(t *testing.T) {
	for _, d := range []document.Document{
		&document.VehicleDocument{RegistrationNumberOfVehicle: "BG000AA", OwnerName: "Ana", ExpiryDate: "01.01.2020."},
		&document.MedicalDocument{GivenName: "Ана", FamilyName: "Анић", DateOfExpiry: "01.01.2020."},
	} {
		v := newCardView(d, time.Now())
		if v.Name == "" || !v.Expired || len(v.Sections) == 0 || v.CanPIN {
			t.Errorf("%T: %+v", d, v)
		}
		if pdf, _, err := d.BuildPdf(); err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) {
			t.Errorf("%T PDF: %v", d, err)
		}
	}
}

func TestBrowserSetup(t *testing.T) {
	home := t.TempDir()
	if keep := os.Getenv("NSS_HOME"); keep != "" {
		home = keep // prava NSS baza, posle je proverava modutil
	}
	b := &browserSetup{home: home, dataHome: filepath.Join(home, ".local/share"), module: pkcs11Module}
	if err := b.set(true); err == nil && os.Getenv("NSS_HOME") == "" {
		t.Error("bez browsera mora da vrati grešku")
	}
	cfg := filepath.Join(home, ".pki/nssdb/pkcs11.txt")
	if os.Getenv("NSS_HOME") == "" {
		os.MkdirAll(filepath.Dir(cfg), 0o700)
		os.WriteFile(cfg, []byte("library=\nname=NSS Internal PKCS #11 Module\nNSS=x\n\nlibrary=/a.so\nname=drugi\n\n"), 0o600)
	}
	original, _ := os.ReadFile(cfg)

	for range 2 { // drugi put ne sme da napravi duplikat
		if err := b.set(true); err != nil {
			t.Fatal(err)
		}
	}
	text, _ := os.ReadFile(cfg)
	if strings.Count(string(text), "name="+moduleName) != 1 || !bytes.HasPrefix(text, bytes.TrimSpace(original)) {
		t.Errorf("pkcs11.txt:\n%s", text)
	}
	if st, _ := b.status(); len(st.Browsers) != 1 || !st.Browsers[0].Enabled {
		t.Errorf("status: %+v", st)
	}
	if os.Getenv("NSS_HOME") != "" {
		return
	}
	if err := b.set(false); err != nil {
		t.Fatal(err)
	}
	if text, _ = os.ReadFile(cfg); !bytes.Equal(text, original) {
		t.Errorf("isključivanje nije vratilo original:\n%s", text)
	}
}

var testStamps = map[string]Stamp{"right": {Visible: true}, "left": {Visible: true, Page: 1, X: 28, Y: 28}, "none": {}}

func testSigner(t *testing.T) (*rsa.PrivateKey, *x509.Certificate) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Đorđe Čolić"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return key, cert
}

func demoPDF(t *testing.T) []byte {
	t.Helper()
	data, _, err := demoDocument().BuildPdf()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSignPDF(t *testing.T) {
	key, cert := testSigner(t)
	input := demoPDF(t)
	for name, stamp := range testStamps {
		out, err := signPDF(input, key, cert, stamp, TSA{}, time.Now())
		if err != nil {
			t.Fatal(name, err)
		}
		if !bytes.HasPrefix(out, input) || !bytes.Contains(out, []byte("/ByteRange")) {
			t.Errorf("%s: potpis nije dopisan na original", name)
		}
		if bytes.Contains(out[len(input):], []byte("/Im1 Do")) != stamp.Visible {
			t.Errorf("%s: vidljiva oznaka mora da bude %v", name, stamp.Visible)
		}
	}
	if _, err := signPDF([]byte("nije pdf"), key, cert, Stamp{}, TSA{}, time.Now()); err == nil {
		t.Error("neispravan PDF mora da vrati grešku")
	}
	if _, err := signPDF(input, key, cert, Stamp{Visible: true, Page: 9}, TSA{}, time.Now()); err == nil {
		t.Error("nepostojeća strana mora da vrati grešku")
	}
	// Oznaka zadata van strane mora da ostane na njoj.
	out, err := signPDF(input, key, cert, Stamp{Visible: true, Page: 1, X: 9000, Y: -50}, TSA{}, time.Now())
	if err != nil || !bytes.Contains(out, []byte("/Rect [385.000000 0.000000 595.000000 72.000000]")) {
		t.Errorf("oznaka nije ostala na strani: %v", err)
	}
}

// Rotirane strane: oznaka staje uspravno, pa su širina i visina zamenjene.
func TestSignRotatedPDF(t *testing.T) {
	key, cert := testSigner(t)
	for rotation, size := range map[int]string{0: "210.000000 72", 90: "72.000000 210", 180: "210.000000 72", 270: "72.000000 210"} {
		input := rotatedPDF(rotation)
		out, err := signPDF(input, key, cert, Stamp{Visible: true, Page: 1, X: 100, Y: 200}, TSA{}, time.Now())
		if err != nil {
			t.Fatal(rotation, err)
		}
		if !bytes.Contains(out[len(input):], []byte("/BBox [0 0 "+size)) {
			t.Errorf("rotacija %d: pogrešne dimenzije oznake", rotation)
		}
		if dir := os.Getenv("OUT"); dir != "" {
			os.WriteFile(filepath.Join(dir, fmt.Sprintf("rot-%d.pdf", rotation)), out, 0o644)
			os.WriteFile(filepath.Join(dir, fmt.Sprintf("ulaz-%d.pdf", rotation)), input, 0o644)
		}
	}
}

// Oznaka sadrži sve podatke iz sertifikata, kao u Adobe Reader-u.
func TestStampText(t *testing.T) {
	name := func(oid asn1.ObjectIdentifier, v string) pkix.AttributeTypeAndValue {
		return pkix.AttributeTypeAndValue{Type: oid, Value: v}
	}
	cert := &x509.Certificate{Subject: pkix.Name{CommonName: "ПРИМЕР ПРИМЕРОВИЋ 012345678 Sign", Names: []pkix.AttributeTypeAndValue{
		name(asn1.ObjectIdentifier{2, 5, 4, 6}, "RS"), name(asn1.ObjectIdentifier{2, 5, 4, 5}, "PNORS-0101000000000"),
		name(asn1.ObjectIdentifier{2, 5, 4, 5}, "CA:RS-012345678"), name(asn1.ObjectIdentifier{2, 5, 4, 4}, "ПРИМЕРОВИЋ"),
		name(asn1.ObjectIdentifier{2, 5, 4, 42}, "ПРИМЕР"), name(asn1.ObjectIdentifier{2, 5, 4, 3}, "ПРИМЕР ПРИМЕРОВИЋ 012345678 Sign"),
	}}}
	now := time.Date(2025, 9, 26, 12, 3, 23, 0, time.FixedZone("", 2*3600))
	left, right := stampText(cert, now, true)
	if !slices.Equal(left, []string{"ПРИМЕР", "ПРИМЕРОВИЋ", "012345678", "Sign"}) || !slices.Equal(right, []string{
		"Digitalno potpisao/la: ПРИМЕР ПРИМЕРОВИЋ 012345678 Sign",
		"DN: c=RS, serialNumber=PNORS-0101000000000, serialNumber=CA:RS-012345678, sn=ПРИМЕРОВИЋ, givenName=ПРИМЕР, cn=ПРИМЕР ПРИМЕРОВИЋ 012345678 Sign",
		"Datum: 2025.09.26 12:03:23 +02'00'",
	}) {
		t.Errorf("oznaka: %q %q", left, right)
	}
	if _, right = stampText(cert, now, false); strings.Contains(strings.Join(right, " "), "0101000000000") || !strings.Contains(right[1], "CA:RS-012345678") {
		t.Errorf("bez JMBG-a: %q", right)
	}
	cert.Subject.CommonName = "Ana Anić 0101000000000-Sign" // stariji zapis
	if left, _ = stampText(cert, now, false); !slices.Equal(left, []string{"Ana", "Anić", "-Sign"}) {
		t.Errorf("stariji naziv: %q", left)
	}
	if dir := os.Getenv("OUT"); dir != "" {
		for _, jmbg := range []bool{true, false} {
			key, signer := testSigner(t)
			cert.Subject.CommonName = "ПРИМЕР ПРИМЕРОВИЋ 012345678 Sign"
			signer.Subject = cert.Subject
			out, err := signPDF(rotatedPDF(0), key, signer, Stamp{Visible: true, JMBG: jmbg}, TSA{}, now)
			if err != nil {
				t.Fatal(err)
			}
			os.WriteFile(filepath.Join(dir, fmt.Sprintf("oznaka-%v.pdf", jmbg)), out, 0o644)
		}
	}
}

func rotatedPDF(rotation int) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	text := "BT /F1 20 Tf 60 700 Td (Rotacija) Tj ET"
	var offsets []int
	for i, obj := range []string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		fmt.Sprintf("<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Rotate %d/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>", rotation),
		fmt.Sprintf("<</Length %d>>\nstream\n%s\nendstream", len(text), text),
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>",
	} {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := b.Len()
	b.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<</Size 6/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", xref)
	return b.Bytes()
}

func TestCheckPDF(t *testing.T) {
	key, cert := testSigner(t)
	input := demoPDF(t)
	if views, err := checkPDF(input); err != nil || len(views) != 0 {
		t.Fatalf("nepotpisan PDF: %v %v", views, err)
	}
	if _, err := checkPDF([]byte("nije pdf")); err == nil {
		t.Error("neispravan PDF mora da vrati grešku")
	}
	sign := func(in []byte) []byte {
		out, err := signPDF(in, key, cert, Stamp{Visible: true}, TSA{}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	one := sign(input)
	two := sign(one)
	check := func(name string, data []byte, statuses ...string) []SignatureView {
		t.Helper()
		views, err := checkPDF(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got []string
		for _, v := range views {
			got = append(got, v.Status)
		}
		if !slices.Equal(got, statuses) {
			t.Errorf("%s: %v, očekivano %v (%+v)", name, got, statuses, views)
		}
		return views
	}
	// Drugi program je ponovo sačuvao fajl, pa potpis nije na zapisanom mestu.
	moved := bytes.Clone(one)
	if m := regexp.MustCompile(`/ByteRange ?\[ ?0 (\d+) (\d+)`).FindSubmatchIndex(moved); m == nil {
		t.Fatal("nema ByteRange")
	} else {
		copy(moved[m[2]:m[3]], fmt.Sprintf("%0*d", m[3]-m[2], 10))
		copy(moved[m[4]:m[5]], fmt.Sprintf("%0*d", m[5]-m[4], 90))
	}
	if v := check("ponovo sačuvan", moved, "bad"); v[0].Name != "Đorđe Čolić" || !strings.Contains(v[0].Notes[0], "ponovo sačuvan") {
		t.Errorf("ponovo sačuvan: %+v", v)
	}
	// Sertifikat je samopotpisan, pa identitet nikad nije potvrđen.
	v := check("jedan potpis", one, "warn")
	if v[0].Name != "Đorđe Čolić" || v[0].Time == "" || len(v[0].Notes) != 1 {
		t.Errorf("pogrešan opis: %+v", v[0])
	}
	check("dva potpisa", two, "warn", "warn")

	changed := bytes.Clone(one)
	changed[len(input)/2] ^= 1
	if v = check("izmenjen sadržaj", changed, "bad"); len(v[0].Notes) != 2 || v[0].Name != "Đorđe Čolić" || strings.Contains(v[0].Notes[0], "ponovo sačuvan") {
		t.Errorf("izmenjen sadržaj: %+v", v[0])
	}

	v = check("dopuna bez potpisa", append(bytes.Clone(one), "\n% dopuna\n"...), "warn")
	if len(v[0].Notes) != 2 {
		t.Errorf("dopuna nije prijavljena: %+v", v[0])
	}

	// Skraćen potpisani opseg ostavlja rupu u kojoj može da stoji drugi sadržaj.
	m := regexp.MustCompile(`/ByteRange ?\[ ?0 (\d+)`).FindSubmatchIndex(one)
	if m == nil {
		t.Fatal("nema ByteRange")
	}
	gap := bytes.Clone(one)
	n, _ := strconv.Atoi(string(one[m[2]:m[3]]))
	copy(gap[m[2]:m[3]], fmt.Sprintf("%0*d", m[3]-m[2], n-100))
	check("rupa u opsegu", gap, "bad")
}

func TestCheckIssuer(t *testing.T) {
	ca, err := x509.ParseCertificate(mupCitizensCA)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkIssuer(ca, time.Now()); err != nil {
		t.Errorf("MUP sertifikat mora da bude prepoznat: %v", err)
	}
	_, cert := testSigner(t)
	if checkIssuer(cert, time.Now()) == nil {
		t.Error("tuđ sertifikat ne sme da bude prepoznat")
	}
}

func TestTheme(t *testing.T) {
	s := &SettingsService{path: filepath.Join(t.TempDir(), "x", "settings.json")}
	if s.theme() != "light" {
		t.Error("podrazumevana tema je svetla")
	}
	if err := s.SetTheme("dark"); err != nil || s.theme() != "dark" {
		t.Errorf("tamna tema nije zapamćena: %v", err)
	}
	if err := s.SetTheme("<script>"); err != nil || s.theme() != "light" {
		t.Errorf("nepoznata tema mora da bude svetla: %v", err)
	}
}
