package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/x509"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strings"
	"time"

	"github.com/digitorus/pdf"
	"github.com/digitorus/pdfsign"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed assets/MUPRootCA4.der
var mupRootCA []byte

//go:embed assets/MUPGradjaniCA4.der
var mupCitizensCA []byte

const (
	stampWidth, stampHeight = 210.0, 72.0 // u tačkama
	stampMargin             = 28.0
)

// Stamp je vidljiva oznaka potpisa. X i Y su donji levi ugao u koordinatama
// strane. Page 0 znači dole desno na poslednjoj strani.
type Stamp struct {
	Visible bool    `json:"visible"`
	Page    int     `json:"page"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	JMBG    bool    `json:"jmbg"` // prikazuje se i matični broj iz sertifikata
}

// signPDF dodaje PAdES-B potpis. Original se ne menja, a raniji potpisi ostaju
// važeći, jer se novi podaci dopisuju na kraj fajla. Sa tsa je potpis PAdES-B-T.
func signPDF(data []byte, signer crypto.Signer, cert *x509.Certificate, stamp Stamp, tsa TSA, now time.Time) (out []byte, err error) {
	defer func() { // oštećen PDF ne sme da sruši aplikaciju
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("PDF je oštećen ili nije podržan: %v", r)
		}
	}()

	doc, err := pdfsign.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("PDF ne može da se otvori: %w", err)
	}

	name := signerName(cert)
	b := doc.Sign(signer, cert, issuerChain(cert)...).
		Format(pdfsign.PAdES_B).
		Type(pdfsign.ApprovalSignature).
		Digest(crypto.SHA256).
		SignerName(name)
	if tsa.URL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), tsaTimeout)
		defer cancel()
		b.Format(pdfsign.PAdES_B_T).Timestamp(tsa.URL).TimestampAuth(tsa.User, tsa.Password).Context(ctx)
	}

	if stamp.Visible {
		pages := doc.Reader().NumPage()
		page := stamp.Page
		if page == 0 {
			page = pages
		}
		if page < 1 || page > pages {
			return nil, errors.New("izabrana strana ne postoji")
		}
		box, rotation, err := pageBox(doc.Reader().Page(page))
		if err != nil {
			return nil, err
		}
		w, h := stampWidth, stampHeight
		if rotation%180 != 0 {
			w, h = h, w
		}
		if box[2]-box[0] < w || box[3]-box[1] < h {
			return nil, errors.New("strana je premala za oznaku; izaberite potpis bez vidljive oznake")
		}
		if stamp.Page == 0 {
			stamp.X, stamp.Y = box[2]-stampMargin-w, box[1]+stampMargin
		}
		// Oznaka uvek ostaje cela na strani.
		x := min(max(stamp.X, box[0]), box[2]-w)
		y := min(max(stamp.Y, box[1]), box[3]-h)
		left, right := stampText(cert, now, stamp.JMBG)
		img, err := stampImage(left, right, rotation)
		if err != nil {
			return nil, err
		}
		look := pdfsign.NewAppearance(w, h)
		look.Image(doc.AddImage("potpis", img)).Rect(0, 0, w, h).ScaleStretch() // tek ovaj poziv dodaje sliku
		b.Appearance(look, x, y).Page(page)
	}

	var buf bytes.Buffer
	if _, err := doc.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// signerName vraća samo ime i prezime. CN na MUP sertifikatima sadrži i JMBG,
// koji ne treba da piše u spisku potpisa.
func signerName(cert *x509.Certificate) string {
	var given, surname string
	for _, n := range cert.Subject.Names {
		v, _ := n.Value.(string)
		switch n.Type.String() {
		case "2.5.4.42":
			given = v
		case "2.5.4.4":
			surname = v
		}
	}
	if name := joinName(given, surname); name != "" {
		return name
	}
	var words []string
	for _, w := range strings.Fields(cert.Subject.CommonName) {
		if !strings.ContainsAny(w, "0123456789") {
			words = append(words, w)
		}
	}
	return strings.Join(words, " ")
}

// issuerChain vraća MUP sertifikate samo ako su zaista izdali ovaj sertifikat.
func issuerChain(cert *x509.Certificate) []*x509.Certificate {
	ca, err1 := x509.ParseCertificate(mupCitizensCA)
	root, err2 := x509.ParseCertificate(mupRootCA)
	if err1 != nil || err2 != nil || cert.CheckSignatureFrom(ca) != nil {
		return nil
	}
	return []*x509.Certificate{ca, root}
}

// pageBox vraća vidljivi deo strane i njenu rotaciju (0, 90, 180 ili 270).
func pageBox(p pdf.Page) (box [4]float64, rotation int, err error) {
	inherited := func(key string) pdf.Value {
		v := p.V
		for range 32 { // zaštita od kružnih referenci
			if x := v.Key(key); !x.IsNull() {
				return x
			}
			v = v.Key("Parent")
		}
		return pdf.Value{}
	}
	rect := func(key string) ([4]float64, bool) {
		b := inherited(key)
		if b.Len() != 4 {
			return [4]float64{}, false
		}
		x0, y0, x1, y1 := b.Index(0).Float64(), b.Index(1).Float64(), b.Index(2).Float64(), b.Index(3).Float64()
		return [4]float64{min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1)}, true
	}
	box, ok := rect("MediaBox")
	if !ok {
		return box, 0, errors.New("PDF nema ispravne dimenzije strane")
	}
	if crop, ok := rect("CropBox"); ok { // vidi se samo presek
		box = [4]float64{max(box[0], crop[0]), max(box[1], crop[1]), min(box[2], crop[2]), min(box[3], crop[3])}
	}
	rotation = int(((inherited("Rotate").Int64()/90)%4+4)%4) * 90
	return box, rotation, nil
}

var jmbgDigits = regexp.MustCompile(`\b\d{13}\b`)

// stampText vraća tekst oznake: levo naziv sertifikata, reč po reč, a desno sve
// podatke o potpisniku i vreme potpisa, istim redom kao Adobe Reader. Bez jmbg
// se izostavlja matični broj, koji MUP upisuje u sertifikat.
func stampText(cert *x509.Certificate, now time.Time, jmbg bool) (left, right []string) {
	short := map[string]string{
		"2.5.4.3": "cn", "2.5.4.4": "sn", "2.5.4.5": "serialNumber", "2.5.4.6": "c", "2.5.4.7": "l", "2.5.4.8": "st",
		"2.5.4.10": "o", "2.5.4.11": "ou", "2.5.4.12": "title", "2.5.4.42": "givenName", "2.5.4.97": "organizationIdentifier",
	}
	clean := func(v string) string {
		if jmbg {
			return v
		}
		return strings.Trim(strings.Join(strings.Fields(jmbgDigits.ReplaceAllString(v, "")), " "), "- ")
	}
	var dn []string
	for _, n := range cert.Subject.Names {
		value := fmt.Sprint(n.Value)
		if !jmbg && strings.HasPrefix(value, "PNO") { // lični broj po standardu ETSI EN 319 412-1
			continue
		}
		name := short[n.Type.String()]
		if name == "" {
			name = n.Type.String()
		}
		if value = clean(value); value != "" {
			dn = append(dn, name+"="+value)
		}
	}
	cn := clean(cert.Subject.CommonName)
	return strings.Fields(cn), []string{
		"Digitalno potpisao/la: " + cn,
		"DN: " + strings.Join(dn, ", "),
		"Datum: " + now.Format("2006.01.02 15:04:05 -07'00'"),
	}
}

// stampImage crta oznaku kao sliku sa providnom pozadinom, jer PDF fontovi
// biblioteke nemaju č, ć, đ i ćirilicu. Na rotiranoj strani okreće je suprotno,
// da bi se videla uspravno.
func stampImage(left, right []string, rotation int) ([]byte, error) {
	const scale = 8 // sitan tekst mora da bude čitak i na štampi
	img := image.NewRGBA(image.Rect(0, 0, stampWidth*scale, stampHeight*scale))

	column := func(ttf []byte, paragraphs []string, x, width, size, least float64, c color.Color) error {
		f, err := opentype.Parse(ttf)
		if err != nil {
			return err
		}
		for ; ; size -= 0.25 { // smanjuje se dok sve ne stane
			face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size * scale, DPI: 72, Hinting: font.HintingNone})
			if err != nil {
				return err
			}
			var lines []string
			whole := true // nijedna reč nije prelomljena
			for _, p := range paragraphs {
				l, w := wrap(face, p, int(width*scale))
				lines, whole = append(lines, l...), whole && w
			}
			height := size * 1.22 * float64(len(lines))
			if size > least && (height > stampHeight-2 || !whole && x == 0) {
				face.Close()
				continue
			}
			y := (stampHeight-height)/2 + size*0.95
			for _, l := range lines {
				d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: face, Dot: fixed.P(int(x*scale), int(y*scale))}
				d.DrawString(l)
				y += size * 1.22
			}
			return face.Close()
		}
	}
	ink := color.RGBA{20, 20, 20, 255}
	if err := errors.Join(
		column(fontRegular, left, 0, 80, 15, 5, ink),
		column(fontRegular, right, 86, stampWidth-87, 6.5, 3, ink),
	); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err := png.Encode(&buf, turnLeft(img, rotation/90))
	return buf.Bytes(), err
}

// wrap prelama tekst na zadatu širinu. Reč šira od reda se deli, a whole je tada false.
func wrap(face font.Face, text string, width int) (lines []string, whole bool) {
	fits := func(s string) bool { return font.MeasureString(face, s).Ceil() <= width }
	whole = true
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && fits(line+" "+word) {
			line += " " + word
			continue
		}
		if line != "" {
			lines = append(lines, line)
		}
		for !fits(word) {
			r := []rune(word)
			n := len(r) - 1
			for n > 1 && !fits(string(r[:n])) {
				n--
			}
			if n < 1 {
				break
			}
			lines, word, whole = append(lines, string(r[:n])), string(r[n:]), false
		}
		line = word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines, whole
}

// turnLeft okreće sliku ulevo zadati broj puta po 90 stepeni.
func turnLeft(img *image.RGBA, times int) *image.RGBA {
	for range times {
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		out := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := range h {
			for x := range w {
				out.SetRGBA(y, w-1-x, img.RGBAAt(x, y))
			}
		}
		img = out
	}
	return img
}
